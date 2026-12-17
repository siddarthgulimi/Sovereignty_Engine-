// Package store owns all application state: app workspaces, users, sessions,
// engine results, flag history, quotas and the audit chain. Every exported
// method takes an app id and only touches that app's namespace, which is how
// workspace segregation is enforced below the API layer.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/panaceavista/sovereignty-suite/internal/engine"
	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

const (
	maxFlowsPerApp       = 15000
	maxAuditsPerAsset    = 25
	maxAssessmentsPerApp = 3000
	routeSamples         = 40
	stateVersion         = 1
)

// AppData is the segregated namespace of one app.
type AppData struct {
	Flows       []m.TransmissionFlagEvent        `json:"flows"`
	Assets      map[string]*m.StorageAsset       `json:"assets"`
	Audits      map[string][]m.StorageAssetAudit `json:"audits"` // newest last
	Flags       map[string]*m.FlagHistoryRecord  `json:"flags"`  // by flag id
	Assessments []m.SovereigntyAssessment        `json:"assessments"`
	ScanRuns    []ScanRun                        `json:"scan_runs"`
	RouteTLS    map[string]string                `json:"route_tls"`
	RouteBytes  map[string][]int64               `json:"route_bytes"`

	fpIndex map[string]string // fingerprint -> flag id
	latest  *m.SovereigntyAssessment
}

// ScanRun records one storage scan run.
type ScanRun struct {
	ID       string    `json:"id"`
	At       time.Time `json:"at"`
	By       string    `json:"by"`
	Assets   int       `json:"assets"`
	Secure   int       `json:"secure"`
	Insecure int       `json:"insecure"`
	Opened   int       `json:"flags_opened"`
	Resolved int       `json:"flags_resolved"`
}

type persisted struct {
	Version int                 `json:"version"`
	SavedAt time.Time           `json:"saved_at"`
	Apps    map[string]*m.App   `json:"apps"`
	Users   map[string]*m.User  `json:"users"`
	Data    map[string]*AppData `json:"data"`
	Audit   []m.AuditEntry      `json:"audit"`
}

// Store is the single source of truth, guarded by one RW mutex.
type Store struct {
	mu       sync.RWMutex
	path     string
	apps     map[string]*m.App
	users    map[string]*m.User
	data     map[string]*AppData
	audit    []m.AuditEntry
	sessions map[string]*Session
	buckets  map[string]*bucket
	live     map[string]chan struct{}
	dirty    bool
	Now      func() time.Time
}

// Session is an authenticated browser session bound to one active app.
type Session struct {
	Token    string    `json:"-"`
	Username string    `json:"username"`
	AppID    string    `json:"app_id"`
	CSRF     string    `json:"csrf"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"last_seen"`
}

// ErrNotFound and friends are mapped to HTTP status codes by the API layer.
var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("forbidden")
	ErrInvalid   = errors.New("invalid request")
)

// QuotaError is returned when a hard quota rejects an operation.
type QuotaError struct {
	Counter  string    `json:"counter"`
	Used     int       `json:"used"`
	Limit    int       `json:"limit"`
	ResetsAt time.Time `json:"resets_at"`
	Message  string    `json:"message"`
}

func (e *QuotaError) Error() string { return e.Message }

// Open loads state from path, seeding demo data when the file does not exist.
func Open(path string) (*Store, bool, error) {
	s := &Store{path: path, apps: map[string]*m.App{}, users: map[string]*m.User{}, data: map[string]*AppData{},
		sessions: map[string]*Session{}, buckets: map[string]*bucket{}, live: map[string]chan struct{}{}, Now: time.Now}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		Seed(s)
		s.mu.Lock()
		s.normaliseAllLocked()
		s.dirty = true
		s.mu.Unlock()
		return s, true, s.Save()
	}
	if err != nil {
		return nil, false, err
	}
	var p persisted
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, false, fmt.Errorf("state file %s is damaged: %w", path, err)
	}
	s.apps, s.users, s.data, s.audit = p.Apps, p.Users, p.Data, p.Audit
	if s.apps == nil {
		s.apps = map[string]*m.App{}
	}
	if s.users == nil {
		s.users = map[string]*m.User{}
	}
	if s.data == nil {
		s.data = map[string]*AppData{}
	}
	s.normaliseAllLocked()
	for id := range s.apps {
		d := s.appData(id)
		d.reindex()
		if n := len(d.Assessments); n > 0 {
			a := d.Assessments[n-1]
			d.latest = &a
		}
	}
	return s, false, nil
}

func (d *AppData) reindex() {
	d.fpIndex = map[string]string{}
	for id, f := range d.Flags {
		d.fpIndex[f.Fingerprint] = id
	}
}

func (s *Store) appData(appID string) *AppData {
	d := s.data[appID]
	if d == nil {
		d = &AppData{}
		s.data[appID] = d
	}
	if d.Assets == nil {
		d.Assets = map[string]*m.StorageAsset{}
	}
	if d.Audits == nil {
		d.Audits = map[string][]m.StorageAssetAudit{}
	}
	if d.Flags == nil {
		d.Flags = map[string]*m.FlagHistoryRecord{}
	}
	if d.RouteTLS == nil {
		d.RouteTLS = map[string]string{}
	}
	if d.RouteBytes == nil {
		d.RouteBytes = map[string][]int64{}
	}
	if d.fpIndex == nil {
		d.reindex()
	}
	return d
}

// Save writes the state atomically (temp file + rename).
func (s *Store) Save() error {
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return nil
	}
	p := persisted{Version: stateVersion, SavedAt: s.Now(), Apps: s.apps, Users: s.users, Data: s.data, Audit: s.audit}
	b, err := json.Marshal(p) // under the lock: maps must not change while encoding
	s.dirty = false
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// AutoSave persists dirty state every interval until stop is closed.
func (s *Store) AutoSave(interval time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			if err := s.Save(); err != nil {
				log.Printf("save failed: %v", err)
			}
		case <-stop:
			return
		}
	}
}

func (s *Store) touch() { s.dirty = true }

// NewID returns a short random id with a prefix.
func NewID(prefix string) string {
	b := make([]byte, 6)
	rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

// ---------------------------------------------------------------- read helpers

// App returns a copy of an app.
func (s *Store) App(appID string) (m.App, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.apps[appID]
	if !ok {
		return m.App{}, ErrNotFound
	}
	return *a, nil
}

// Apps returns all apps sorted by name.
func (s *Store) Apps() []m.App {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]m.App, 0, len(s.apps))
	for _, a := range s.apps {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AppName < out[j].AppName })
	return out
}

// routeHistory adapts AppData to engine.RouteHistory.
type routeHistory struct{ d *AppData }

func (r routeHistory) LastTLS(route string) string { return r.d.RouteTLS[route] }
func (r routeHistory) MedianBytes(route string) (float64, int) {
	v := r.d.RouteBytes[route]
	if len(v) == 0 {
		return 0, 0
	}
	c := append([]int64(nil), v...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	return float64(c[len(c)/2]), len(c)
}

var _ engine.RouteHistory = routeHistory{}
