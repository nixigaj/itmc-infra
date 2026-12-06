package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"itmc.se/server/internal/config"
	"itmc.se/server/internal/db"
)

type adminUser struct {
	creds []webauthn.Credential
}

func (u *adminUser) WebAuthnID() []byte                         { return []byte("itmc-admin") }
func (u *adminUser) WebAuthnName() string                       { return "admin@itmc.se" }
func (u *adminUser) WebAuthnDisplayName() string                { return "ITMC Administratör" }
func (u *adminUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

type pendingChallenge struct {
	Session   *webauthn.SessionData
	Label     string
	CreatedAt time.Time
}

type WebAuthnManager struct {
	wa    *webauthn.WebAuthn
	store *db.Store

	mu          sync.Mutex
	regPending  map[string]pendingChallenge
	authPending map[string]pendingChallenge
}

func NewWebAuthnManager(cfg *config.Config, store *db.Store) (*WebAuthnManager, error) {
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: cfg.RPName,
		RPID:          cfg.RPID,
		RPOrigins:     []string{cfg.PublicURL},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementPreferred,
			UserVerification: protocol.VerificationPreferred,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("init webauthn: %w", err)
	}
	return &WebAuthnManager{
		wa:          wa,
		store:       store,
		regPending:  make(map[string]pendingChallenge),
		authPending: make(map[string]pendingChallenge),
	}, nil
}

func (m *WebAuthnManager) loadAdminUser() (*adminUser, error) {
	rows, err := m.store.ListAdminCredentials()
	if err != nil {
		return nil, err
	}
	creds := make([]webauthn.Credential, 0, len(rows))
	for _, r := range rows {
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(r.CredentialJSON), &c); err != nil {
			continue
		}
		creds = append(creds, c)
	}
	return &adminUser{creds: creds}, nil
}

func (m *WebAuthnManager) cleanupLocked() {
	cutoff := time.Now().Add(-5 * time.Minute)
	for k, v := range m.regPending {
		if v.CreatedAt.Before(cutoff) {
			delete(m.regPending, k)
		}
	}
	for k, v := range m.authPending {
		if v.CreatedAt.Before(cutoff) {
			delete(m.authPending, k)
		}
	}
}

func (m *WebAuthnManager) BeginRegistration(label string) (challengeID string, options *protocol.CredentialCreation, err error) {
	user, err := m.loadAdminUser()
	if err != nil {
		return "", nil, err
	}

	opts := []webauthn.RegistrationOption{
		webauthn.WithExclusions(webauthn.Credentials(user.creds).CredentialDescriptors()),
	}
	creation, sess, err := m.wa.BeginRegistration(user, opts...)
	if err != nil {
		return "", nil, err
	}

	id, err := db.RandomToken(24)
	if err != nil {
		return "", nil, err
	}

	m.mu.Lock()
	m.cleanupLocked()
	m.regPending[id] = pendingChallenge{
		Session:   sess,
		Label:     label,
		CreatedAt: time.Now(),
	}
	m.mu.Unlock()

	return id, creation, nil
}

func (m *WebAuthnManager) FinishRegistration(challengeID string, r *http.Request) (*db.AdminCredential, error) {
	m.mu.Lock()
	pending, ok := m.regPending[challengeID]
	if ok {
		delete(m.regPending, challengeID)
	}
	m.mu.Unlock()

	if !ok || time.Since(pending.CreatedAt) > 5*time.Minute {
		return nil, errors.New("registreringssessionen har gått ut, försök igen")
	}

	user, err := m.loadAdminUser()
	if err != nil {
		return nil, err
	}

	cred, err := m.wa.FinishRegistration(user, *pending.Session, r)
	if err != nil {
		return nil, fmt.Errorf("webauthn registration failed: %w", err)
	}

	credJSON, err := json.Marshal(cred)
	if err != nil {
		return nil, err
	}

	credID := base64.RawURLEncoding.EncodeToString(cred.ID)
	label := pending.Label
	if label == "" {
		label = "Säkerhetsnyckel"
	}

	return m.store.AddAdminCredential(credID, label, string(credJSON))
}

func (m *WebAuthnManager) BeginLogin() (challengeID string, options *protocol.CredentialAssertion, err error) {
	user, err := m.loadAdminUser()
	if err != nil {
		return "", nil, err
	}
	if len(user.creds) == 0 {
		return "", nil, errors.New("inga säkerhetsnycklar är registrerade ännu")
	}

	assertion, sess, err := m.wa.BeginLogin(user)
	if err != nil {
		return "", nil, err
	}

	id, err := db.RandomToken(24)
	if err != nil {
		return "", nil, err
	}

	m.mu.Lock()
	m.cleanupLocked()
	m.authPending[id] = pendingChallenge{
		Session:   sess,
		CreatedAt: time.Now(),
	}
	m.mu.Unlock()

	return id, assertion, nil
}

func (m *WebAuthnManager) FinishLogin(challengeID string, r *http.Request) (credentialID string, err error) {
	m.mu.Lock()
	pending, ok := m.authPending[challengeID]
	if ok {
		delete(m.authPending, challengeID)
	}
	m.mu.Unlock()

	if !ok || time.Since(pending.CreatedAt) > 5*time.Minute {
		return "", errors.New("inloggningssessionen har gått ut, försök igen")
	}

	user, err := m.loadAdminUser()
	if err != nil {
		return "", err
	}

	cred, err := m.wa.FinishLogin(user, *pending.Session, r)
	if err != nil {
		return "", fmt.Errorf("webauthn login failed: %w", err)
	}

	credID := base64.RawURLEncoding.EncodeToString(cred.ID)
	if credJSON, err := json.Marshal(cred); err == nil {
		_ = m.store.UpdateAdminCredentialJSON(credID, string(credJSON))
	}

	return credID, nil
}
