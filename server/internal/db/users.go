package db

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

var (
	ErrUUIDAlreadyClaimed = errors.New("minecraft uuid already claimed")
	ErrLastAdminKey       = errors.New("cannot delete the last admin security key")
)

type AdminCredential struct {
	ID             string     `json:"id"`
	Label          string     `json:"label"`
	CredentialJSON string     `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
	LastUsedAt     *time.Time `json:"last_used_at"`
}

type User struct {
	DiscordID           string     `json:"discord_id"`
	DiscordUsername     string     `json:"discord_username"`
	DiscordGlobalName   string     `json:"discord_global_name"`
	DiscordAvatar       string     `json:"discord_avatar"`
	MCUUID              string     `json:"mc_uuid"`
	MCUsername          string     `json:"mc_username"`
	MCUsernameUpdatedAt *time.Time `json:"mc_username_updated_at"`
	MCLastSeenAt        *time.Time `json:"mc_last_seen_at"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type Guest struct {
	ID                  string     `json:"id"`
	SponsorDiscordID    string     `json:"sponsor_discord_id"`
	SponsorName         string     `json:"sponsor_name,omitempty"`
	SponsorUsername     string     `json:"sponsor_username,omitempty"`
	MCUUID              string     `json:"mc_uuid"`
	MCUsername          string     `json:"mc_username"`
	MCUsernameUpdatedAt time.Time  `json:"mc_username_updated_at"`
	MCLastSeenAt        *time.Time `json:"mc_last_seen_at"`
	Programme           string     `json:"programme"`
	IsAlumni            bool       `json:"is_alumni"`
	PledgeAcceptedAt    time.Time  `json:"pledge_accepted_at"`
	PledgeVersion       string     `json:"pledge_version"`
	CreatedAt           time.Time  `json:"created_at"`
}

type Session struct {
	TokenHash    string
	Kind         string // "user" or "admin"
	Subject      string
	CredentialID string
	CreatedAt    time.Time
	ExpiresAt    time.Time
}

type AuditEntry struct {
	ID         int64     `json:"id"`
	ActorType  string    `json:"actor_type"`
	ActorID    string    `json:"actor_id"`
	ActorName  string    `json:"actor_name"`
	Action     string    `json:"action"`
	TargetUUID string    `json:"target_uuid"`
	TargetName string    `json:"target_name"`
	Details    string    `json:"details"`
	CreatedAt  time.Time `json:"created_at"`
}

// Admin WebAuthn credentials

func (s *Store) CountAdminCredentials() (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM admin_credentials`).Scan(&count)
	return count, err
}

func (s *Store) ListAdminCredentials() ([]AdminCredential, error) {
	rows, err := s.db.Query(`SELECT id, label, credential_json, created_at, last_used_at FROM admin_credentials ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]AdminCredential, 0)
	for rows.Next() {
		var c AdminCredential
		var lastUsed sql.NullTime
		if err := rows.Scan(&c.ID, &c.Label, &c.CredentialJSON, &c.CreatedAt, &lastUsed); err != nil {
			return nil, err
		}
		if lastUsed.Valid {
			t := lastUsed.Time
			c.LastUsedAt = &t
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Store) AddAdminCredential(id, label, credJSON string) (*AdminCredential, error) {
	now := nowUTC()
	_, err := s.db.Exec(
		`INSERT INTO admin_credentials (id, label, credential_json, created_at) VALUES (?, ?, ?, ?)`,
		id, strings.TrimSpace(label), credJSON, now,
	)
	if err != nil {
		return nil, err
	}
	return &AdminCredential{
		ID:             id,
		Label:          strings.TrimSpace(label),
		CredentialJSON: credJSON,
		CreatedAt:      now,
	}, nil
}

func (s *Store) UpdateAdminCredentialJSON(id, credJSON string) error {
	_, err := s.db.Exec(
		`UPDATE admin_credentials SET credential_json = ?, last_used_at = ? WHERE id = ?`,
		credJSON, nowUTC(), id,
	)
	return err
}

func (s *Store) DeleteAdminCredential(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM admin_credentials`).Scan(&count); err != nil {
		return err
	}
	if count <= 1 {
		return ErrLastAdminKey
	}

	res, err := tx.Exec(`DELETE FROM admin_credentials WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// Users

func (s *Store) UpsertDiscordUser(discordID, username, globalName, avatar string) (*User, error) {
	now := nowUTC()
	_, err := s.db.Exec(
		`INSERT INTO users (discord_id, discord_username, discord_global_name, discord_avatar, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(discord_id) DO UPDATE SET
		   discord_username = excluded.discord_username,
		   discord_global_name = excluded.discord_global_name,
		   discord_avatar = excluded.discord_avatar,
		   updated_at = excluded.updated_at`,
		discordID, username, globalName, avatar, now, now,
	)
	if err != nil {
		return nil, err
	}
	return s.GetUserByDiscordID(discordID)
}

func (s *Store) GetUserByDiscordID(discordID string) (*User, error) {
	var u User
	var mcUUID sql.NullString
	var mcUpdated, mcSeen sql.NullTime
	err := s.db.QueryRow(
		`SELECT discord_id, discord_username, discord_global_name, discord_avatar,
		        mc_uuid, mc_username, mc_username_updated_at, mc_last_seen_at, created_at, updated_at
		 FROM users WHERE discord_id = ?`, discordID,
	).Scan(
		&u.DiscordID, &u.DiscordUsername, &u.DiscordGlobalName, &u.DiscordAvatar,
		&mcUUID, &u.MCUsername, &mcUpdated, &mcSeen, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if mcUUID.Valid {
		u.MCUUID = mcUUID.String
	}
	if mcUpdated.Valid {
		t := mcUpdated.Time
		u.MCUsernameUpdatedAt = &t
	}
	if mcSeen.Valid {
		t := mcSeen.Time
		u.MCLastSeenAt = &t
	}
	return &u, nil
}

func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.db.Query(
		`SELECT discord_id, discord_username, discord_global_name, discord_avatar,
		        mc_uuid, mc_username, mc_username_updated_at, mc_last_seen_at, created_at, updated_at
		 FROM users ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]User, 0)
	for rows.Next() {
		var u User
		var mcUUID sql.NullString
		var mcUpdated, mcSeen sql.NullTime
		if err := rows.Scan(
			&u.DiscordID, &u.DiscordUsername, &u.DiscordGlobalName, &u.DiscordAvatar,
			&mcUUID, &u.MCUsername, &mcUpdated, &mcSeen, &u.CreatedAt, &u.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if mcUUID.Valid {
			u.MCUUID = mcUUID.String
		}
		if mcUpdated.Valid {
			t := mcUpdated.Time
			u.MCUsernameUpdatedAt = &t
		}
		if mcSeen.Valid {
			t := mcSeen.Time
			u.MCLastSeenAt = &t
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

// isUUIDClaimedTx checks whether a UUID is already used by another user or any guest.
func isUUIDClaimedTx(tx *sql.Tx, uuid string, excludeUserDiscordID string) (bool, error) {
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE mc_uuid = ? AND discord_id != ?`, uuid, excludeUserDiscordID).Scan(&count); err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	if err := tx.QueryRow(`SELECT COUNT(*) FROM guests WHERE mc_uuid = ?`, uuid).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *Store) SetUserMinecraft(discordID, mcUUID, mcUsername string) (oldUUID string, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var existing sql.NullString
	if err := tx.QueryRow(`SELECT mc_uuid FROM users WHERE discord_id = ?`, discordID).Scan(&existing); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	if existing.Valid {
		oldUUID = existing.String
	}

	now := nowUTC()
	if mcUUID == "" {
		_, err = tx.Exec(
			`UPDATE users SET mc_uuid = NULL, mc_username = '', mc_username_updated_at = NULL, updated_at = ? WHERE discord_id = ?`,
			now, discordID,
		)
	} else {
		claimed, err := isUUIDClaimedTx(tx, mcUUID, discordID)
		if err != nil {
			return "", err
		}
		if claimed {
			return "", ErrUUIDAlreadyClaimed
		}
		_, err = tx.Exec(
			`UPDATE users SET mc_uuid = ?, mc_username = ?, mc_username_updated_at = ?, updated_at = ? WHERE discord_id = ?`,
			mcUUID, mcUsername, now, now, discordID,
		)
	}
	if err != nil {
		return "", err
	}
	return oldUUID, tx.Commit()
}

// Guests

func (s *Store) ListGuestsBySponsor(sponsorDiscordID string) ([]Guest, error) {
	rows, err := s.db.Query(
		`SELECT g.id, g.sponsor_discord_id, g.mc_uuid, g.mc_username, g.mc_username_updated_at, g.mc_last_seen_at,
		        g.programme, g.is_alumni, g.pledge_accepted_at, g.pledge_version, g.created_at
		 FROM guests g WHERE g.sponsor_discord_id = ? ORDER BY g.created_at ASC`, sponsorDiscordID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Guest, 0)
	for rows.Next() {
		var g Guest
		var seen sql.NullTime
		var alumni int
		if err := rows.Scan(
			&g.ID, &g.SponsorDiscordID, &g.MCUUID, &g.MCUsername, &g.MCUsernameUpdatedAt, &seen,
			&g.Programme, &alumni, &g.PledgeAcceptedAt, &g.PledgeVersion, &g.CreatedAt,
		); err != nil {
			return nil, err
		}
		g.IsAlumni = alumni != 0
		if seen.Valid {
			t := seen.Time
			g.MCLastSeenAt = &t
		}
		list = append(list, g)
	}
	return list, rows.Err()
}

func (s *Store) ListAllGuests() ([]Guest, error) {
	rows, err := s.db.Query(
		`SELECT g.id, g.sponsor_discord_id, u.discord_global_name, u.discord_username,
		        g.mc_uuid, g.mc_username, g.mc_username_updated_at, g.mc_last_seen_at,
		        g.programme, g.is_alumni, g.pledge_accepted_at, g.pledge_version, g.created_at
		 FROM guests g
		 JOIN users u ON u.discord_id = g.sponsor_discord_id
		 ORDER BY g.created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Guest, 0)
	for rows.Next() {
		var g Guest
		var seen sql.NullTime
		var alumni int
		if err := rows.Scan(
			&g.ID, &g.SponsorDiscordID, &g.SponsorName, &g.SponsorUsername,
			&g.MCUUID, &g.MCUsername, &g.MCUsernameUpdatedAt, &seen,
			&g.Programme, &alumni, &g.PledgeAcceptedAt, &g.PledgeVersion, &g.CreatedAt,
		); err != nil {
			return nil, err
		}
		g.IsAlumni = alumni != 0
		if seen.Valid {
			t := seen.Time
			g.MCLastSeenAt = &t
		}
		list = append(list, g)
	}
	return list, rows.Err()
}

func (s *Store) AddGuest(sponsorDiscordID, mcUUID, mcUsername, programme string, isAlumni bool) (*Guest, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	claimed, err := isUUIDClaimedTx(tx, mcUUID, "")
	if err != nil {
		return nil, err
	}
	if claimed {
		return nil, ErrUUIDAlreadyClaimed
	}

	id, err := RandomID()
	if err != nil {
		return nil, err
	}
	now := nowUTC()
	alumniInt := 0
	if isAlumni {
		alumniInt = 1
	}

	_, err = tx.Exec(
		`INSERT INTO guests (id, sponsor_discord_id, mc_uuid, mc_username, mc_username_updated_at,
		                     programme, is_alumni, pledge_accepted_at, pledge_version, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, sponsorDiscordID, mcUUID, mcUsername, now,
		strings.TrimSpace(programme), alumniInt, now, CurrentPledgeVersion, now,
	)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Guest{
		ID:                  id,
		SponsorDiscordID:    sponsorDiscordID,
		MCUUID:              mcUUID,
		MCUsername:          mcUsername,
		MCUsernameUpdatedAt: now,
		Programme:           strings.TrimSpace(programme),
		IsAlumni:            isAlumni,
		PledgeAcceptedAt:    now,
		PledgeVersion:       CurrentPledgeVersion,
		CreatedAt:           now,
	}, nil
}

func (s *Store) GetGuestByID(id string) (*Guest, error) {
	var g Guest
	var seen sql.NullTime
	var alumni int
	err := s.db.QueryRow(
		`SELECT id, sponsor_discord_id, mc_uuid, mc_username, mc_username_updated_at, mc_last_seen_at,
		        programme, is_alumni, pledge_accepted_at, pledge_version, created_at
		 FROM guests WHERE id = ?`, id,
	).Scan(
		&g.ID, &g.SponsorDiscordID, &g.MCUUID, &g.MCUsername, &g.MCUsernameUpdatedAt, &seen,
		&g.Programme, &alumni, &g.PledgeAcceptedAt, &g.PledgeVersion, &g.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g.IsAlumni = alumni != 0
	if seen.Valid {
		t := seen.Time
		g.MCLastSeenAt = &t
	}
	return &g, nil
}

func (s *Store) DeleteGuest(id string) (*Guest, error) {
	g, err := s.GetGuestByID(id)
	if err != nil {
		return nil, err
	}
	_, err = s.db.Exec(`DELETE FROM guests WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	return g, nil
}

// Whitelist & Player Updates

func (s *Store) ListAllowedUUIDs() ([]string, error) {
	rows, err := s.db.Query(`
		SELECT mc_uuid FROM users WHERE mc_uuid IS NOT NULL AND mc_uuid != ''
		UNION
		SELECT mc_uuid FROM guests WHERE mc_uuid != ''
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	uuids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		uuids = append(uuids, id)
	}
	return uuids, rows.Err()
}

func (s *Store) UpdateCachedUsername(mcUUID, mcUsername string, touchSeen bool) error {
	now := nowUTC()
	if touchSeen {
		_, err := s.db.Exec(
			`UPDATE users SET mc_username = ?, mc_username_updated_at = ?, mc_last_seen_at = ? WHERE mc_uuid = ?`,
			mcUsername, now, now, mcUUID,
		)
		if err != nil {
			return err
		}
		_, err = s.db.Exec(
			`UPDATE guests SET mc_username = ?, mc_username_updated_at = ?, mc_last_seen_at = ? WHERE mc_uuid = ?`,
			mcUsername, now, now, mcUUID,
		)
		return err
	}

	_, err := s.db.Exec(
		`UPDATE users SET mc_username = ?, mc_username_updated_at = ? WHERE mc_uuid = ?`,
		mcUsername, now, mcUUID,
	)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`UPDATE guests SET mc_username = ?, mc_username_updated_at = ? WHERE mc_uuid = ?`,
		mcUsername, now, mcUUID,
	)
	return err
}

// Sessions

func (s *Store) CreateSession(kind, subject, credentialID string, ttl time.Duration) (string, error) {
	raw, err := RandomToken(32)
	if err != nil {
		return "", err
	}
	hash := HashToken(raw)
	now := nowUTC()
	_, err = s.db.Exec(
		`INSERT INTO sessions (token_hash, kind, subject, credential_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
		hash, kind, subject, credentialID, now, now.Add(ttl),
	)
	if err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Store) GetSession(rawToken, kind string) (*Session, error) {
	hash := HashToken(rawToken)
	var sess Session
	err := s.db.QueryRow(
		`SELECT token_hash, kind, subject, credential_id, created_at, expires_at
		 FROM sessions WHERE token_hash = ? AND kind = ?`, hash, kind,
	).Scan(&sess.TokenHash, &sess.Kind, &sess.Subject, &sess.CredentialID, &sess.CreatedAt, &sess.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if time.Now().UTC().After(sess.ExpiresAt) {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, hash)
		return nil, ErrNotFound
	}
	return &sess, nil
}

func (s *Store) DeleteSession(rawToken string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, HashToken(rawToken))
	return err
}

func (s *Store) CleanupExpiredSessions() error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at < ?`, nowUTC())
	return err
}

// Audit Log

func (s *Store) AddAudit(actorType, actorID, actorName, action, targetUUID, targetName, details string) error {
	_, err := s.db.Exec(
		`INSERT INTO audit_log (actor_type, actor_id, actor_name, action, target_uuid, target_name, details, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		actorType, actorID, actorName, action, targetUUID, targetName, details, nowUTC(),
	)
	return err
}

func (s *Store) ListAudit(limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT id, actor_type, actor_id, actor_name, action, target_uuid, target_name, details, created_at
		 FROM audit_log ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]AuditEntry, 0)
	for rows.Next() {
		var a AuditEntry
		if err := rows.Scan(&a.ID, &a.ActorType, &a.ActorID, &a.ActorName, &a.Action, &a.TargetUUID, &a.TargetName, &a.Details, &a.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}
