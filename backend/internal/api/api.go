// Package api exposes the embedded engine over a local REST API. Every request
// is resolved to exactly one app workspace (from the session or the API key),
// and handlers only ever pass that app id to the store.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/panaceavista/sovereignty-suite/internal/engine"
	m "github.com/panaceavista/sovereignty-suite/internal/model"
	"github.com/panaceavista/sovereignty-suite/internal/store"
)

const cookieName = "sov_session"

// Server wires the store to HTTP.
type Server struct {
	S       *store.Store
	Web     fs.FS
	Version string
	Started time.Time
}

// ctx is the resolved identity for one request.
type ctx struct {
	user      *m.User
	session   *store.Session
	key       *m.AppWorkspaceCredential
	appID     string
	role      m.Role
	principal string
	token     string
}

func (c *ctx) can(scope string) bool {
	if c.key != nil {
		for _, s := range c.key.Scopes {
			if s == scope {
				return true
			}
		}
		return false
	}
	need := map[string]m.Role{"read": m.RoleViewer, "triage": m.RoleAnalyst, "scan": m.RoleAnalyst, "simulate": m.RoleAnalyst,
		"configure": m.RoleAppOwner, "keys": m.RoleAppOwner, "quota": m.RoleTeamAdmin, "admin": m.RoleTeamAdmin, "ingest": m.RoleAnalyst}
	r, ok := need[scope]
	return ok && c.role.Rank() >= r.Rank()
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func failErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		fail(w, 404, "not found")
	case errors.Is(err, store.ErrForbidden):
		fail(w, 403, "forbidden")
	default:
		fail(w, 400, err.Error())
	}
}

func quotaFail(w http.ResponseWriter, q *store.QuotaError) {
	w.Header().Set("Retry-After", strconv.Itoa(int(time.Until(q.ResetsAt).Seconds())+1))
	writeJSON(w, 429, map[string]any{"error": q.Message, "quota": q})
}

func readJSON(r *http.Request, v any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("invalid JSON: %v", err)
	}
	return nil
}

// resolve authenticates a request (session cookie or X-API-Key).
func (s *Server) resolve(r *http.Request) (*ctx, bool) {
	if k := r.Header.Get("X-API-Key"); k != "" {
		cred, ok := s.S.KeyAuth(k)
		if !ok {
			return nil, false
		}
		return &ctx{key: &cred, appID: cred.AppID, role: m.RoleViewer, principal: "key:" + cred.Principal}, true
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		return nil, false
	}
	se, u, ok := s.S.SessionFor(c.Value)
	if !ok {
		return nil, false
	}
	return &ctx{user: u, session: se, appID: se.AppID, role: store.RoleFor(u, se.AppID), principal: u.Username, token: c.Value}, true
}

type handler func(w http.ResponseWriter, r *http.Request, c *ctx)

// auth wraps a handler with authentication, CSRF and scope checks.
func (s *Server) auth(scope string, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := s.resolve(r)
		if !ok {
			fail(w, 401, "sign in required")
			return
		}
		if c.session != nil && r.Method != http.MethodGet && r.Header.Get("X-CSRF-Token") != c.session.CSRF {
			fail(w, 403, "missing or invalid CSRF token")
			return
		}
		if c.role == "" && c.key == nil {
			fail(w, 403, "no access to this app workspace")
			return
		}
		if !c.can(scope) {
			fail(w, 403, "your role ("+string(c.role)+") does not allow: "+scope)
			return
		}
		h(w, r, c)
	}
}

// Routes builds the HTTP handler.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	// public
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"status": "ok", "version": s.Version, "uptime_s": int(time.Since(s.Started).Seconds())})
	})
	mux.HandleFunc("GET /api/v1/auth/demo-users", s.demoUsers)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err == nil {
			s.S.Logout(c.Value)
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/v1/auth/me", s.auth("read", s.me))
	mux.HandleFunc("POST /api/v1/auth/switch", s.auth("read", s.switchApp))
	mux.HandleFunc("POST /api/v1/auth/password", s.auth("read", s.password))

	// workspace / app specs
	mux.HandleFunc("GET /api/v1/apps", s.auth("read", s.listApps))
	mux.HandleFunc("POST /api/v1/apps", s.auth("read", s.createApp))
	mux.HandleFunc("GET /api/v1/app", s.auth("read", s.getApp))
	mux.HandleFunc("PUT /api/v1/app/spec", s.auth("configure", s.updateSpec))
	mux.HandleFunc("PUT /api/v1/app/policy", s.auth("configure", s.updatePolicy))
	mux.HandleFunc("PUT /api/v1/app/tags", s.auth("configure", s.upsertTag))
	mux.HandleFunc("DELETE /api/v1/app/tags/{tag}", s.auth("configure", s.deleteTag))
	// ATAG (Application & Dataset Sovereignty Tagging)
	mux.HandleFunc("GET /api/v1/atags", s.auth("read", s.atags))
	mux.HandleFunc("PUT /api/v1/atags", s.auth("configure", s.upsertTag))
	mux.HandleFunc("DELETE /api/v1/atags/{tag}", s.auth("configure", s.deleteTag))
	mux.HandleFunc("POST /api/v1/app/keys", s.auth("keys", s.createKey))
	mux.HandleFunc("DELETE /api/v1/app/keys/{id}", s.auth("keys", s.revokeKey))
	mux.HandleFunc("GET /api/v1/app/quota", s.auth("read", s.quota))
	mux.HandleFunc("PUT /api/v1/app/quota", s.auth("quota", s.setQuota))

	// engine
	mux.HandleFunc("GET /api/v1/overview", s.auth("read", s.overview))
	mux.HandleFunc("GET /api/v1/assessment", s.auth("read", s.assessment))
	mux.HandleFunc("GET /api/v1/assessment/history", s.auth("read", s.assessmentHistory))
	mux.HandleFunc("GET /api/v1/transmissions", s.auth("read", s.transmissions))
	mux.HandleFunc("GET /api/v1/transmissions/{id}", s.auth("read", s.transmission))
	mux.HandleFunc("POST /api/v1/ingest/transmissions", s.auth("ingest", s.ingest))
	mux.HandleFunc("POST /api/v1/evaluate", s.auth("read", s.dryRun))
	mux.HandleFunc("GET /api/v1/storage", s.auth("read", s.storage))
	mux.HandleFunc("GET /api/v1/storage/runs", s.auth("read", s.scanRuns))
	mux.HandleFunc("GET /api/v1/storage/{id}", s.auth("read", s.storageAsset))
	mux.HandleFunc("PUT /api/v1/storage", s.auth("ingest", s.upsertAsset))
	mux.HandleFunc("DELETE /api/v1/storage/{id}", s.auth("configure", s.deleteAsset))
	mux.HandleFunc("POST /api/v1/storage/scan", s.auth("scan", s.scan))
	mux.HandleFunc("POST /api/v1/storage/{id}/remediate", s.auth("scan", s.remediate))
	mux.HandleFunc("GET /api/v1/flags", s.auth("read", s.flags))
	mux.HandleFunc("GET /api/v1/flags/analytics", s.auth("read", s.flagAnalytics))
	mux.HandleFunc("GET /api/v1/flags/{id}", s.auth("read", s.flag))
	mux.HandleFunc("POST /api/v1/flags/{id}/status", s.auth("triage", s.flagStatus))
	mux.HandleFunc("GET /api/v1/audit", s.auth("read", s.auditList))
	mux.HandleFunc("GET /api/v1/audit/verify", s.auth("read", func(w http.ResponseWriter, r *http.Request, c *ctx) { writeJSON(w, 200, s.S.VerifyAudit()) }))
	mux.HandleFunc("GET /api/v1/catalog", s.auth("read", s.catalog))
	mux.HandleFunc("GET /api/v1/rules", s.auth("read", func(w http.ResponseWriter, r *http.Request, c *ctx) { writeJSON(w, 200, engine.RuleCatalog) }))
	mux.HandleFunc("GET /api/v1/scenarios", s.auth("read", s.scenarios))
	mux.HandleFunc("POST /api/v1/scenarios/{id}/run", s.auth("simulate", s.runScenario))
	mux.HandleFunc("POST /api/v1/simulation/live", s.auth("simulate", s.liveFeed))
	mux.HandleFunc("GET /api/v1/export", s.auth("read", s.export))

	// team admin
	mux.HandleFunc("GET /api/v1/admin/overview", s.auth("admin", func(w http.ResponseWriter, r *http.Request, c *ctx) { writeJSON(w, 200, s.S.AdminOverview()) }))
	mux.HandleFunc("GET /api/v1/admin/users", s.auth("admin", func(w http.ResponseWriter, r *http.Request, c *ctx) { writeJSON(w, 200, s.S.Users()) }))
	mux.HandleFunc("PUT /api/v1/admin/users", s.auth("admin", s.upsertUser))
	mux.HandleFunc("GET /api/v1/admin/audit", s.auth("admin", func(w http.ResponseWriter, r *http.Request, c *ctx) {
		writeJSON(w, 200, s.S.AuditEntries("*", r.URL.Query().Get("action"), atoi(r.URL.Query().Get("limit"), 300)))
	}))

	mux.Handle("/", s.static())
	return securityHeaders(mux)
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:")
		h.ServeHTTP(w, r)
	})
}

// static serves the embedded React build, falling back to index.html.
func (s *Server) static() http.Handler {
	files := http.FileServerFS(s.Web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(s.Web, p); err != nil {
			r.URL.Path = "/"
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

func atoi(s string, d int) int {
	if v, err := strconv.Atoi(s); err == nil && v >= 0 {
		return v
	}
	return d
}

func splitQ(r *http.Request, k string) []string {
	v := r.URL.Query().Get(k)
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	for _, f := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
