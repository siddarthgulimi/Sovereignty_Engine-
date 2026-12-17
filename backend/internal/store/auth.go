package store

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

const pbkdfIter = 120000

func hashPassword(salt, pw string) string {
	k, _ := pbkdf2.Key(sha256.New, pw, []byte(salt), pbkdfIter, 32)
	return hex.EncodeToString(k)
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func hashKey(secret string) string {
	h := sha256.Sum256([]byte("sov-key|" + secret))
	return hex.EncodeToString(h[:])
}

// newUser builds a user with a hashed password (caller stores it).
func newUser(username, display, pw string, admin bool, now time.Time) *m.User {
	salt := randHex(16)
	return &m.User{Username: username, DisplayName: display, Salt: salt, Hash: hashPassword(salt, pw), TeamAdmin: admin, CreatedAt: now}
}

// Grant gives a user a role in an app workspace.
func grant(u *m.User, appID string, role m.Role, now time.Time) {
	for i := range u.Grants {
		if u.Grants[i].AppID == appID {
			u.Grants[i].Role = role
			return
		}
	}
	u.Grants = append(u.Grants, m.AppWorkspaceCredential{CredentialID: NewID("cred"), AppID: appID, Kind: m.CredUserLogin, Principal: u.Username,
		Role: role, Scopes: scopesFor(role), CreatedAt: now})
}

func scopesFor(r m.Role) []string {
	switch r {
	case m.RoleTeamAdmin:
		return []string{"read", "triage", "scan", "simulate", "configure", "keys", "quota", "admin"}
	case m.RoleAppOwner:
		return []string{"read", "triage", "scan", "simulate", "configure", "keys"}
	case m.RoleAnalyst:
		return []string{"read", "triage", "scan", "simulate"}
	}
	return []string{"read"}
}

// RoleFor returns the user's role in an app ("" if no access).
func RoleFor(u *m.User, appID string) m.Role {
	if u.TeamAdmin {
		return m.RoleTeamAdmin
	}
	for _, g := range u.Grants {
		if g.AppID == appID && !g.Revoked {
			return g.Role
		}
	}
	return ""
}

// LoginResult is returned to the API after a password check.
type LoginResult struct {
	User  m.User
	Token string
}

// Login checks a password (with lockout after 5 failures for 5 minutes) and creates a session.
func (s *Store) Login(username, password, appID string) (LoginResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now()
	u, ok := s.users[strings.ToLower(strings.TrimSpace(username))]
	if !ok {
		hashPassword("x", password) // equalise timing
		s.auditLocked(now, "", username, "auth.login_failed", "unknown user")
		return LoginResult{}, fmt.Errorf("invalid username or password")
	}
	if u.LockedUntil != nil && now.Before(*u.LockedUntil) {
		return LoginResult{}, fmt.Errorf("account locked after repeated failures; try again after %s", u.LockedUntil.Format("15:04"))
	}
	if !hmac.Equal([]byte(hashPassword(u.Salt, password)), []byte(u.Hash)) {
		u.FailedCount++
		if u.FailedCount >= 5 {
			t := now.Add(5 * time.Minute)
			u.LockedUntil = &t
			u.FailedCount = 0
		}
		s.auditLocked(now, "", u.Username, "auth.login_failed", "wrong password")
		return LoginResult{}, fmt.Errorf("invalid username or password")
	}
	if appID != "" && RoleFor(u, appID) == "" {
		s.auditLocked(now, appID, u.Username, "auth.workspace_denied", "no credential for this app workspace")
		return LoginResult{}, fmt.Errorf("these credentials are not authorised for that app workspace")
	}
	if appID == "" {
		for _, a := range s.sortedAppIDsFor(u) {
			appID = a
			break
		}
	}
	u.FailedCount, u.LockedUntil = 0, nil
	u.LastLogin = &now
	tok := randHex(32)
	s.sessions[tok] = &Session{Token: tok, Username: u.Username, AppID: appID, CSRF: randHex(16), Created: now, LastSeen: now}
	s.auditLocked(now, appID, u.Username, "auth.login", "signed in to workspace "+appID)
	return LoginResult{User: *u, Token: tok}, nil
}

func (s *Store) sortedAppIDsFor(u *m.User) []string {
	var ids []string
	for _, a := range s.appsSorted() {
		if RoleFor(u, a.AppID) != "" {
			ids = append(ids, a.AppID)
		}
	}
	return ids
}

func (s *Store) appsSorted() []*m.App {
	out := make([]*m.App, 0, len(s.apps))
	for _, a := range s.apps {
		out = append(out, a)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].AppName < out[j-1].AppName; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// SessionFor validates a token; sessions expire after 12 hours idle.
func (s *Store) SessionFor(tok string) (*Session, *m.User, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	se, ok := s.sessions[tok]
	if !ok {
		return nil, nil, false
	}
	now := s.Now()
	if now.Sub(se.LastSeen) > 12*time.Hour {
		delete(s.sessions, tok)
		return nil, nil, false
	}
	se.LastSeen = now
	u, ok := s.users[se.Username]
	if !ok {
		return nil, nil, false
	}
	cp := *se
	uc := *u
	return &cp, &uc, true
}

// SwitchApp moves a session to another app the user may access.
func (s *Store) SwitchApp(tok, appID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	se, ok := s.sessions[tok]
	if !ok {
		return ErrForbidden
	}
	u := s.users[se.Username]
	if _, ok := s.apps[appID]; !ok {
		return ErrNotFound
	}
	if u == nil || RoleFor(u, appID) == "" {
		s.auditLocked(s.Now(), appID, se.Username, "auth.workspace_denied", "switch refused")
		return ErrForbidden
	}
	from := se.AppID
	se.AppID = appID
	s.auditLocked(s.Now(), appID, se.Username, "auth.workspace_switch", "from "+from)
	return nil
}

// Logout ends a session.
func (s *Store) Logout(tok string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if se, ok := s.sessions[tok]; ok {
		s.auditLocked(s.Now(), se.AppID, se.Username, "auth.logout", "")
		delete(s.sessions, tok)
	}
}

// ChangePassword updates a user's password after verifying the current one.
func (s *Store) ChangePassword(username, current, next string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[username]
	if !ok {
		return ErrNotFound
	}
	if !hmac.Equal([]byte(hashPassword(u.Salt, current)), []byte(u.Hash)) {
		return fmt.Errorf("current password is incorrect")
	}
	if len(next) < 8 {
		return fmt.Errorf("new password must be at least 8 characters")
	}
	u.Salt = randHex(16)
	u.Hash = hashPassword(u.Salt, next)
	s.auditLocked(s.Now(), "", username, "auth.password_changed", "")
	return nil
}

// Users lists users without secrets.
func (s *Store) Users() []m.User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []m.User
	for _, u := range s.users {
		c := *u
		c.Salt, c.Hash = "", ""
		out = append(out, c)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Username < out[j-1].Username; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// UpsertUser creates or updates a user (team admin only, checked by API).
func (s *Store) UpsertUser(actor, username, display, password string, admin bool, grants map[string]m.Role) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return fmt.Errorf("username required")
	}
	now := s.Now()
	u, ok := s.users[username]
	if !ok {
		if len(password) < 8 {
			return fmt.Errorf("password must be at least 8 characters")
		}
		u = newUser(username, display, password, admin, now)
		s.users[username] = u
	} else {
		if display != "" {
			u.DisplayName = display
		}
		u.TeamAdmin = admin
		if password != "" {
			if len(password) < 8 {
				return fmt.Errorf("password must be at least 8 characters")
			}
			u.Salt = randHex(16)
			u.Hash = hashPassword(u.Salt, password)
		}
	}
	for i := range u.Grants {
		if _, keep := grants[u.Grants[i].AppID]; !keep {
			u.Grants[i].Revoked = true
		}
	}
	for app, role := range grants {
		if _, ok := s.apps[app]; !ok {
			continue
		}
		grant(u, app, role, now)
		for i := range u.Grants {
			if u.Grants[i].AppID == app {
				u.Grants[i].Revoked = false
				u.Grants[i].Scopes = scopesFor(role)
			}
		}
	}
	s.auditLocked(now, "", actor, "admin.user_upsert", fmt.Sprintf("%s (admin=%v, %d app grants)", username, admin, len(grants)))
	return nil
}

// ---------------------------------------------------------------- API keys

// CreateKey issues an ingest/read key for an app. The secret is returned once.
func (s *Store) CreateKey(appID, actor, label string, kind m.CredentialKind) (m.AppWorkspaceCredential, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return m.AppWorkspaceCredential{}, "", ErrNotFound
	}
	if kind != m.CredIngestKey && kind != m.CredReadKey {
		return m.AppWorkspaceCredential{}, "", ErrInvalid
	}
	prefix := map[m.CredentialKind]string{m.CredIngestKey: "sk_ing_", m.CredReadKey: "sk_read_"}[kind]
	secret := prefix + randHex(20)
	scopes := []string{"read"}
	if kind == m.CredIngestKey {
		scopes = []string{"ingest", "scan"}
	}
	c := m.AppWorkspaceCredential{CredentialID: NewID("key"), AppID: appID, Kind: kind, Principal: strings.TrimSpace(label), Role: m.RoleViewer,
		Scopes: scopes, KeyPrefix: secret[:len(prefix)+6], SecretHash: hashKey(secret), CreatedAt: s.Now(), CreatedBy: actor}
	if c.Principal == "" {
		c.Principal = string(kind)
	}
	a.Keys = append(a.Keys, c)
	s.auditLocked(s.Now(), appID, actor, "keys.created", fmt.Sprintf("%s %s (%s…)", kind, c.Principal, c.KeyPrefix))
	c.SecretHash = ""
	return c, secret, nil
}

// RevokeKey disables a key.
func (s *Store) RevokeKey(appID, actor, keyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return ErrNotFound
	}
	for i := range a.Keys {
		if a.Keys[i].CredentialID == keyID {
			now := s.Now()
			a.Keys[i].Revoked, a.Keys[i].RevokedAt = true, &now
			s.auditLocked(now, appID, actor, "keys.revoked", a.Keys[i].Principal+" ("+a.Keys[i].KeyPrefix+"…)")
			return nil
		}
	}
	return ErrNotFound
}

// KeyAuth resolves an API key to its app workspace credential.
func (s *Store) KeyAuth(secret string) (m.AppWorkspaceCredential, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := hashKey(secret)
	for _, a := range s.apps {
		for i := range a.Keys {
			k := &a.Keys[i]
			if !k.Revoked && hmac.Equal([]byte(k.SecretHash), []byte(h)) {
				now := s.Now()
				k.LastUsedAt = &now
				return *k, true
			}
		}
	}
	return m.AppWorkspaceCredential{}, false
}
