package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

const genesis = "0000000000000000000000000000000000000000000000000000000000000000"

func entryHash(e m.AuditEntry) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%s|%s|%s|%s|%s", e.PrevHash, e.Seq, e.At.UTC().Format(time.RFC3339Nano), e.AppID, e.Actor, e.Action, e.Detail)))
	return hex.EncodeToString(h[:])
}

// auditLocked appends a hash-chained entry. Caller holds s.mu.
func (s *Store) auditLocked(at time.Time, appID, actor, action, detail string) {
	prev, seq := genesis, int64(1)
	if n := len(s.audit); n > 0 {
		prev, seq = s.audit[n-1].Hash, s.audit[n-1].Seq+1
	}
	e := m.AuditEntry{Seq: seq, At: at.UTC(), AppID: appID, Actor: actor, Action: action, Detail: detail, PrevHash: prev}
	e.Hash = entryHash(e)
	s.audit = append(s.audit, e)
	s.touch()
}

// Audit appends an entry (locking).
func (s *Store) Audit(appID, actor, action, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auditLocked(s.Now(), appID, actor, action, detail)
}

// AuditEntries returns the newest entries for one app (or all when appID == "*").
func (s *Store) AuditEntries(appID, action string, limit int) []m.AuditEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []m.AuditEntry{}
	for i := len(s.audit) - 1; i >= 0 && len(out) < limit; i-- {
		e := s.audit[i]
		if appID != "*" && e.AppID != appID {
			continue
		}
		if action != "" && !strings.HasPrefix(e.Action, action) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// VerifyResult reports the integrity of the whole chain.
type VerifyResult struct {
	OK       bool   `json:"ok"`
	Entries  int    `json:"entries"`
	BrokenAt int64  `json:"broken_at,omitempty"`
	Message  string `json:"message"`
	HeadHash string `json:"head_hash"`
}

// VerifyAudit recomputes every hash of the chain.
func (s *Store) VerifyAudit() VerifyResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	prev := genesis
	for _, e := range s.audit {
		if e.PrevHash != prev || entryHash(e) != e.Hash {
			return VerifyResult{OK: false, Entries: len(s.audit), BrokenAt: e.Seq, Message: fmt.Sprintf("chain broken at entry #%d: the entry or the one before it was modified", e.Seq)}
		}
		prev = e.Hash
	}
	return VerifyResult{OK: true, Entries: len(s.audit), HeadHash: prev, Message: fmt.Sprintf("all %d entries verified; head %s…", len(s.audit), prev[:16])}
}
