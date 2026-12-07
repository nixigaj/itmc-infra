package db

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

const (
	SettingDiscordClientID      = "discord_client_id"
	SettingDiscordClientSecret  = "discord_client_secret"
	SettingDiscordBotToken      = "discord_bot_token"
	SettingDiscordInviteURL     = "discord_invite_url"
	SettingHomeMarkdown         = "home_markdown"
	SettingMaxGuestsPerUser     = "max_guests_per_user"
	SettingKickMessageNotListed = "kick_message_not_listed"

	SettingNtfyEnabled   = "ntfy_enabled"
	SettingNtfyServerURL = "ntfy_server_url"
	SettingNtfyTopic     = "ntfy_topic"
	SettingNtfyToken     = "ntfy_token"
	SettingNtfyPriority  = "ntfy_priority"
)

const (
	DefaultMaxGuestsPerUser = 5
	DefaultKickMessage      = "Du har inte åtkomst till den här servern. Registrera dig på itmc.se"
	CurrentPledgeVersion    = "2026-v1"
	DefaultHomeMarkdown     = "# Välkommen till ITMC\n\n" +
		"ITMC är Minecraft-servrarna för IT-programmet vid Uppsala universitet.\n\n" +
		"## Kom igång\n\n" +
		"1. Klicka på **Logga in med Discord** uppe i menyraden.\n" +
		"2. Registrera ditt Minecraft-användarnamn under **Mitt konto** (`/konto`).\n" +
		"3. Anslut till servern — din åtkomst aktiveras i realtid.\n\n" +
		"## Gäster\n\n" +
		"Som IT-student kan du även bjuda in vänner som är nuvarande studenter, doktorander, forskare eller alumner vid Uppsala universitet direkt från [Mitt konto](/konto).\n\n" +
		"> **Integritet:** Vi begär endast din grundläggande Discord-identitet (`identify`) och ser aldrig vilka andra Discord-servrar du är med i.\n"
)

var ErrNotFound = errors.New("not found")

type DiscordConfig struct {
	ClientID        string `json:"client_id"`
	ClientSecretSet bool   `json:"client_secret_set"`
	BotTokenSet     bool   `json:"bot_token_set"`
	ClientSecret    string `json:"-"`
	BotToken        string `json:"-"`
}

type DiscordGuild struct {
	GuildID string    `json:"guild_id"`
	Name    string    `json:"name"`
	AddedAt time.Time `json:"added_at"`
}

type MCServer struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	TokenPrefix     string     `json:"token_prefix"`
	CreatedAt       time.Time  `json:"created_at"`
	RotatedAt       time.Time  `json:"rotated_at"`
	LastConnectedAt *time.Time `json:"last_connected_at"`
}

func (s *Store) GetSetting(key string) (string, error) {
	var val string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return val, err
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, nowUTC(),
	)
	return err
}

func (s *Store) GetDiscordConfig() (*DiscordConfig, error) {
	cid, err := s.GetSetting(SettingDiscordClientID)
	if err != nil {
		return nil, err
	}
	csec, err := s.GetSetting(SettingDiscordClientSecret)
	if err != nil {
		return nil, err
	}
	bot, err := s.GetSetting(SettingDiscordBotToken)
	if err != nil {
		return nil, err
	}
	return &DiscordConfig{
		ClientID:        cid,
		ClientSecret:    csec,
		BotToken:        bot,
		ClientSecretSet: csec != "",
		BotTokenSet:     bot != "",
	}, nil
}

func (s *Store) SaveDiscordConfig(clientID, clientSecret, botToken string, updateSecret, updateBot bool) error {
	if err := s.SetSetting(SettingDiscordClientID, strings.TrimSpace(clientID)); err != nil {
		return err
	}
	if updateSecret {
		if err := s.SetSetting(SettingDiscordClientSecret, strings.TrimSpace(clientSecret)); err != nil {
			return err
		}
	}
	if updateBot {
		if err := s.SetSetting(SettingDiscordBotToken, strings.TrimSpace(botToken)); err != nil {
			return err
		}
	}
	return nil
}

type NtfyConfig struct {
	Enabled   bool   `json:"enabled"`
	ServerURL string `json:"server_url"`
	Topic     string `json:"topic"`
	TokenSet  bool   `json:"token_set"`
	Token     string `json:"-"`
	Priority  string `json:"priority"`
}

func (s *Store) GetNtfyConfig() (*NtfyConfig, error) {
	enabledStr, err := s.GetSetting(SettingNtfyEnabled)
	if err != nil {
		return nil, err
	}
	serverURL, err := s.GetSetting(SettingNtfyServerURL)
	if err != nil {
		return nil, err
	}
	topic, err := s.GetSetting(SettingNtfyTopic)
	if err != nil {
		return nil, err
	}
	token, err := s.GetSetting(SettingNtfyToken)
	if err != nil {
		return nil, err
	}
	priority, err := s.GetSetting(SettingNtfyPriority)
	if err != nil {
		return nil, err
	}
	if serverURL == "" {
		serverURL = "https://ntfy.sh"
	}
	if priority == "" {
		priority = "3"
	}
	return &NtfyConfig{
		Enabled:   enabledStr == "true",
		ServerURL: serverURL,
		Topic:     topic,
		Token:     token,
		TokenSet:  token != "",
		Priority:  priority,
	}, nil
}

func (s *Store) SaveNtfyConfig(enabled bool, serverURL, topic, token, priority string, updateToken, clearToken bool) error {
	enVal := "false"
	if enabled {
		enVal = "true"
	}
	if err := s.SetSetting(SettingNtfyEnabled, enVal); err != nil {
		return err
	}
	if err := s.SetSetting(SettingNtfyServerURL, strings.TrimRight(strings.TrimSpace(serverURL), "/")); err != nil {
		return err
	}
	if err := s.SetSetting(SettingNtfyTopic, strings.Trim(strings.TrimSpace(topic), "/")); err != nil {
		return err
	}
	prio := strings.TrimSpace(priority)
	if prio == "" {
		prio = "3"
	}
	if err := s.SetSetting(SettingNtfyPriority, prio); err != nil {
		return err
	}
	if clearToken {
		if err := s.SetSetting(SettingNtfyToken, ""); err != nil {
			return err
		}
	} else if updateToken {
		if err := s.SetSetting(SettingNtfyToken, strings.TrimSpace(token)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetMaxGuestsPerUser() int {
	v, err := s.GetSetting(SettingMaxGuestsPerUser)
	if err != nil || v == "" {
		return DefaultMaxGuestsPerUser
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return DefaultMaxGuestsPerUser
	}
	return n
}

func (s *Store) SetMaxGuestsPerUser(n int) error {
	if n < 0 {
		n = 0
	}
	return s.SetSetting(SettingMaxGuestsPerUser, strconv.Itoa(n))
}

func (s *Store) GetKickMessageNotListed() string {
	v, err := s.GetSetting(SettingKickMessageNotListed)
	if err != nil || strings.TrimSpace(v) == "" {
		return DefaultKickMessage
	}
	return v
}

func (s *Store) SetKickMessageNotListed(msg string) error {
	return s.SetSetting(SettingKickMessageNotListed, strings.TrimSpace(msg))
}

func (s *Store) GetDiscordInviteURL() string {
	v, err := s.GetSetting(SettingDiscordInviteURL)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

func (s *Store) SetDiscordInviteURL(inviteURL string) error {
	return s.SetSetting(SettingDiscordInviteURL, strings.TrimSpace(inviteURL))
}

func (s *Store) GetHomeMarkdown() string {
	v, err := s.GetSetting(SettingHomeMarkdown)
	if err != nil || strings.TrimSpace(v) == "" {
		return DefaultHomeMarkdown
	}
	return v
}

func (s *Store) SetHomeMarkdown(md string) error {
	return s.SetSetting(SettingHomeMarkdown, md)
}

// Uploads

type Upload struct {
	ID           string    `json:"id"`
	Filename     string    `json:"filename"`
	OriginalName string    `json:"original_name"`
	ContentType  string    `json:"content_type"`
	SizeBytes    int64     `json:"size_bytes"`
	URL          string    `json:"url"`
	CreatedAt    time.Time `json:"created_at"`
}

func (s *Store) CreateUpload(id, filename, originalName, contentType string, sizeBytes int64) (*Upload, error) {
	now := nowUTC()
	_, err := s.db.Exec(
		`INSERT INTO uploads (id, filename, original_name, content_type, size_bytes, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		id, filename, originalName, contentType, sizeBytes, now,
	)
	if err != nil {
		return nil, err
	}
	return &Upload{
		ID:           id,
		Filename:     filename,
		OriginalName: originalName,
		ContentType:  contentType,
		SizeBytes:    sizeBytes,
		URL:          "/uploads/" + filename,
		CreatedAt:    now,
	}, nil
}

func (s *Store) ListUploads() ([]Upload, error) {
	rows, err := s.db.Query(
		`SELECT id, filename, original_name, content_type, size_bytes, created_at
		 FROM uploads ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Upload, 0)
	for rows.Next() {
		var u Upload
		if err := rows.Scan(&u.ID, &u.Filename, &u.OriginalName, &u.ContentType, &u.SizeBytes, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.URL = "/uploads/" + u.Filename
		list = append(list, u)
	}
	return list, rows.Err()
}

func (s *Store) GetUploadByID(id string) (*Upload, error) {
	var u Upload
	err := s.db.QueryRow(
		`SELECT id, filename, original_name, content_type, size_bytes, created_at
		 FROM uploads WHERE id = ?`, id,
	).Scan(&u.ID, &u.Filename, &u.OriginalName, &u.ContentType, &u.SizeBytes, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.URL = "/uploads/" + u.Filename
	return &u, nil
}

func (s *Store) GetUploadByFilename(filename string) (*Upload, error) {
	var u Upload
	err := s.db.QueryRow(
		`SELECT id, filename, original_name, content_type, size_bytes, created_at
		 FROM uploads WHERE filename = ?`, filename,
	).Scan(&u.ID, &u.Filename, &u.OriginalName, &u.ContentType, &u.SizeBytes, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.URL = "/uploads/" + u.Filename
	return &u, nil
}

func (s *Store) DeleteUpload(id string) (*Upload, error) {
	u, err := s.GetUploadByID(id)
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(`DELETE FROM uploads WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return u, nil
}

// Discord Guilds

func (s *Store) ListDiscordGuilds() ([]DiscordGuild, error) {
	rows, err := s.db.Query(`SELECT guild_id, name, added_at FROM discord_guilds ORDER BY added_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	guilds := make([]DiscordGuild, 0)
	for rows.Next() {
		var g DiscordGuild
		if err := rows.Scan(&g.GuildID, &g.Name, &g.AddedAt); err != nil {
			return nil, err
		}
		guilds = append(guilds, g)
	}
	return guilds, rows.Err()
}

func (s *Store) UpsertDiscordGuild(guildID, name string) error {
	_, err := s.db.Exec(
		`INSERT INTO discord_guilds (guild_id, name, added_at) VALUES (?, ?, ?)
		 ON CONFLICT(guild_id) DO UPDATE SET name = CASE WHEN excluded.name != '' THEN excluded.name ELSE discord_guilds.name END`,
		strings.TrimSpace(guildID), strings.TrimSpace(name), nowUTC(),
	)
	return err
}

func (s *Store) DeleteDiscordGuild(guildID string) error {
	res, err := s.db.Exec(`DELETE FROM discord_guilds WHERE guild_id = ?`, guildID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// MC Servers

func RandomToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func RandomID() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateMCServer(name, description string) (*MCServer, string, error) {
	id, err := RandomID()
	if err != nil {
		return nil, "", err
	}
	rawToken, err := RandomToken(32)
	if err != nil {
		return nil, "", err
	}
	fullToken := "itmc_" + rawToken
	hash := HashToken(fullToken)
	prefix := fullToken[:12]
	now := nowUTC()

	_, err = s.db.Exec(
		`INSERT INTO mc_servers (id, name, description, token_hash, token_prefix, created_at, rotated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, strings.TrimSpace(name), strings.TrimSpace(description), hash, prefix, now, now,
	)
	if err != nil {
		return nil, "", err
	}
	return &MCServer{
		ID:          id,
		Name:        strings.TrimSpace(name),
		Description: strings.TrimSpace(description),
		TokenPrefix: prefix,
		CreatedAt:   now,
		RotatedAt:   now,
	}, fullToken, nil
}

func (s *Store) ListMCServers() ([]MCServer, error) {
	rows, err := s.db.Query(
		`SELECT id, name, description, token_prefix, created_at, rotated_at, last_connected_at
		 FROM mc_servers ORDER BY created_at ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]MCServer, 0)
	for rows.Next() {
		var m MCServer
		var lastConn sql.NullTime
		if err := rows.Scan(&m.ID, &m.Name, &m.Description, &m.TokenPrefix, &m.CreatedAt, &m.RotatedAt, &lastConn); err != nil {
			return nil, err
		}
		if lastConn.Valid {
			t := lastConn.Time
			m.LastConnectedAt = &t
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (s *Store) RotateMCServerToken(id string) (*MCServer, string, error) {
	rawToken, err := RandomToken(32)
	if err != nil {
		return nil, "", err
	}
	fullToken := "itmc_" + rawToken
	hash := HashToken(fullToken)
	prefix := fullToken[:12]
	now := nowUTC()

	res, err := s.db.Exec(
		`UPDATE mc_servers SET token_hash = ?, token_prefix = ?, rotated_at = ? WHERE id = ?`,
		hash, prefix, now, id,
	)
	if err != nil {
		return nil, "", err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, "", ErrNotFound
	}
	srv, err := s.GetMCServerByID(id)
	return srv, fullToken, err
}

func (s *Store) GetMCServerByID(id string) (*MCServer, error) {
	var m MCServer
	var lastConn sql.NullTime
	err := s.db.QueryRow(
		`SELECT id, name, description, token_prefix, created_at, rotated_at, last_connected_at
		 FROM mc_servers WHERE id = ?`, id,
	).Scan(&m.ID, &m.Name, &m.Description, &m.TokenPrefix, &m.CreatedAt, &m.RotatedAt, &lastConn)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if lastConn.Valid {
		t := lastConn.Time
		m.LastConnectedAt = &t
	}
	return &m, nil
}

func (s *Store) AuthenticateMCServerToken(rawToken string) (*MCServer, error) {
	hash := HashToken(strings.TrimSpace(rawToken))
	var m MCServer
	var lastConn sql.NullTime
	err := s.db.QueryRow(
		`SELECT id, name, description, token_prefix, created_at, rotated_at, last_connected_at
		 FROM mc_servers WHERE token_hash = ?`, hash,
	).Scan(&m.ID, &m.Name, &m.Description, &m.TokenPrefix, &m.CreatedAt, &m.RotatedAt, &lastConn)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if lastConn.Valid {
		t := lastConn.Time
		m.LastConnectedAt = &t
	}
	return &m, nil
}

func (s *Store) TouchMCServerConnected(id string) error {
	_, err := s.db.Exec(`UPDATE mc_servers SET last_connected_at = ? WHERE id = ?`, nowUTC(), id)
	return err
}

func (s *Store) DeleteMCServer(id string) error {
	res, err := s.db.Exec(`DELETE FROM mc_servers WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
