package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"itmc.se/server/internal/auth"
	"itmc.se/server/internal/config"
	"itmc.se/server/internal/db"
	"itmc.se/server/internal/discord"
	"itmc.se/server/internal/markdown"
	"itmc.se/server/internal/mojang"
	"itmc.se/server/internal/ntfy"
	"itmc.se/server/internal/version"
	"itmc.se/server/internal/webembed"
	"itmc.se/server/internal/ws"
)

const (
	userSessionCookie  = "itmc_user_session"
	adminSessionCookie = "itmc_admin_session"
	oauthStateCookie   = "itmc_oauth_state"

	userSessionTTL  = 14 * 24 * time.Hour
	adminSessionTTL = 12 * time.Hour
)

type Server struct {
	cfg        *config.Config
	store      *db.Store
	wa         *auth.WebAuthnManager
	discord    *discord.Client
	mojang     *mojang.Client
	ntfy       *ntfy.Client
	md         *markdown.Renderer
	uploadsDir string
	hub        *ws.Hub
	mux        *http.ServeMux
	staticFS   fs.FS

	refreshMu       sync.Mutex
	refreshInFlight map[string]struct{}
}

func NewServer(cfg *config.Config, store *db.Store, wa *auth.WebAuthnManager, hub *ws.Hub) (*Server, error) {
	staticFS, err := webembed.FS()
	if err != nil {
		return nil, err
	}
	uploadsDir := "./data/uploads"
	if cfg.DBPath != "" && cfg.DBPath != ":memory:" {
		uploadsDir = filepath.Join(filepath.Dir(cfg.DBPath), "uploads")
	}
	s := &Server{
		cfg:             cfg,
		store:           store,
		wa:              wa,
		discord:         discord.NewClient(),
		mojang:          mojang.NewClient(),
		ntfy:            ntfy.NewClient(),
		md:              markdown.NewRenderer(),
		uploadsDir:      uploadsDir,
		hub:             hub,
		mux:             http.NewServeMux(),
		staticFS:        staticFS,
		refreshInFlight: make(map[string]struct{}),
	}
	s.registerRoutes()
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "same-origin")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) registerRoutes() {
	// WebSocket for Minecraft servers
	s.mux.HandleFunc("GET /ws/server", s.hub.HandleWebSocket)

	// Health / Bootstrap / Front Page Content & Uploaded Images
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/bootstrap", s.handleBootstrap)
	s.mux.HandleFunc("GET /api/home", s.handleGetHome)
	s.mux.HandleFunc("GET /uploads/{filename}", s.handleServeUpload)

	// First-launch FIDO2 setup
	s.mux.HandleFunc("POST /api/setup/webauthn/begin", s.handleSetupBegin)
	s.mux.HandleFunc("POST /api/setup/webauthn/finish", s.handleSetupFinish)

	// Discord OAuth2 (user login)
	s.mux.HandleFunc("GET /api/auth/discord/login", s.handleDiscordLogin)
	s.mux.HandleFunc("GET /api/auth/discord/callback", s.handleDiscordCallback)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleUserLogout)

	// Authenticated User Portal
	s.mux.HandleFunc("GET /api/me", s.requireUser(s.handleGetMe))
	s.mux.HandleFunc("PUT /api/me/minecraft", s.requireUser(s.handleSetMyMinecraft))
	s.mux.HandleFunc("DELETE /api/me/minecraft", s.requireUser(s.handleDeleteMyMinecraft))
	s.mux.HandleFunc("POST /api/me/guests", s.requireUser(s.handleAddGuest))
	s.mux.HandleFunc("DELETE /api/me/guests/{id}", s.requireUser(s.handleDeleteGuest))

	// Admin FIDO2 Login & Logout
	s.mux.HandleFunc("POST /api/admin/auth/begin", s.handleAdminLoginBegin)
	s.mux.HandleFunc("POST /api/admin/auth/finish", s.handleAdminLoginFinish)
	s.mux.HandleFunc("POST /api/admin/auth/logout", s.handleAdminLogout)
	s.mux.HandleFunc("GET /api/admin/auth/me", s.handleAdminSessionStatus)

	// Admin Protected Endpoints
	s.mux.HandleFunc("GET /api/admin/overview", s.requireAdmin(s.handleAdminOverview))
	s.mux.HandleFunc("GET /api/admin/settings", s.requireAdmin(s.handleAdminGetSettings))
	s.mux.HandleFunc("PUT /api/admin/settings/general", s.requireAdmin(s.handleAdminSaveGeneralSettings))
	s.mux.HandleFunc("PUT /api/admin/settings/discord", s.requireAdmin(s.handleAdminSaveDiscordConfig))
	s.mux.HandleFunc("PUT /api/admin/settings/ntfy", s.requireAdmin(s.handleAdminSaveNtfyConfig))
	s.mux.HandleFunc("POST /api/admin/ntfy/test", s.requireAdmin(s.handleAdminTestNtfy))

	// Admin Discord Guilds & Test Tools
	s.mux.HandleFunc("POST /api/admin/discord/guilds", s.requireAdmin(s.handleAdminAddGuild))
	s.mux.HandleFunc("DELETE /api/admin/discord/guilds/{guildId}", s.requireAdmin(s.handleAdminDeleteGuild))
	s.mux.HandleFunc("POST /api/admin/discord/test-bot", s.requireAdmin(s.handleAdminTestBot))
	s.mux.HandleFunc("POST /api/admin/discord/test-guilds", s.requireAdmin(s.handleAdminTestGuilds))
	s.mux.HandleFunc("POST /api/admin/discord/test-member", s.requireAdmin(s.handleAdminTestMember))

	// Admin MC Servers & Token Rotation & Test Tools
	s.mux.HandleFunc("GET /api/admin/servers", s.requireAdmin(s.handleAdminListServers))
	s.mux.HandleFunc("POST /api/admin/servers", s.requireAdmin(s.handleAdminCreateServer))
	s.mux.HandleFunc("POST /api/admin/servers/{id}/rotate", s.requireAdmin(s.handleAdminRotateServer))
	s.mux.HandleFunc("DELETE /api/admin/servers/{id}", s.requireAdmin(s.handleAdminDeleteServer))
	s.mux.HandleFunc("POST /api/admin/servers/{id}/sync", s.requireAdmin(s.handleAdminSyncServer))
	s.mux.HandleFunc("POST /api/admin/servers/{id}/ping", s.requireAdmin(s.handleAdminPingServer))

	// Admin Passkeys / Hardware Keys
	s.mux.HandleFunc("GET /api/admin/passkeys", s.requireAdmin(s.handleAdminListPasskeys))
	s.mux.HandleFunc("POST /api/admin/passkeys/begin", s.requireAdmin(s.handleAdminAddPasskeyBegin))
	s.mux.HandleFunc("POST /api/admin/passkeys/finish", s.requireAdmin(s.handleAdminAddPasskeyFinish))
	s.mux.HandleFunc("DELETE /api/admin/passkeys/{id}", s.requireAdmin(s.handleAdminDeletePasskey))

	// Admin Whitelist Management & Audit Log
	s.mux.HandleFunc("GET /api/admin/players", s.requireAdmin(s.handleAdminListPlayers))
	s.mux.HandleFunc("DELETE /api/admin/users/{discordId}/minecraft", s.requireAdmin(s.handleAdminClearUserMC))
	s.mux.HandleFunc("DELETE /api/admin/guests/{id}", s.requireAdmin(s.handleAdminDeleteGuest))
	s.mux.HandleFunc("POST /api/admin/players/{uuid}/refresh", s.requireAdmin(s.handleAdminRefreshMojang))
	s.mux.HandleFunc("GET /api/admin/audit", s.requireAdmin(s.handleAdminAuditLog))

	// Admin Front Page Content & Image Uploads
	s.mux.HandleFunc("GET /api/admin/content", s.requireAdmin(s.handleAdminGetContent))
	s.mux.HandleFunc("PUT /api/admin/content", s.requireAdmin(s.handleAdminSaveContent))
	s.mux.HandleFunc("POST /api/admin/content/preview", s.requireAdmin(s.handleAdminPreviewContent))
	s.mux.HandleFunc("POST /api/admin/uploads", s.requireAdmin(s.handleAdminUploadImage))
	s.mux.HandleFunc("DELETE /api/admin/uploads/{id}", s.requireAdmin(s.handleAdminDeleteUpload))

	// Static SPA fallback
	s.mux.HandleFunc("/", s.handleSPA)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	mode, _ := s.store.JournalMode()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"version":      version.Version,
		"journal_mode": mode,
	})
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ws/") || strings.HasPrefix(r.URL.Path, "/uploads/") {
		writeError(w, http.StatusNotFound, "Resursen hittades inte")
		return
	}

	cleaned := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if cleaned != "" && cleaned != "." {
		if f, err := s.staticFS.Open(cleaned); err == nil {
			stat, err := f.Stat()
			_ = f.Close()
			if err == nil && !stat.IsDir() {
				http.FileServer(http.FS(s.staticFS)).ServeHTTP(w, r)
				return
			}
		}
	}

	data, err := fs.ReadFile(s.staticFS, "index.html")
	if err != nil {
		http.Error(w, "index.html missing", http.StatusInternalServerError)
		return
	}

	htmlStr := string(data)
	if strings.Contains(htmlStr, "__ITMC_INITIAL_DATA__") {
		payload := map[string]any{
			"home_html": s.md.Render(s.store.GetHomeMarkdown()),
		}
		if boot, err := s.buildBootstrap(r); err == nil {
			payload["bootstrap"] = boot
		}
		// json.Marshal escapes '<', '>', '&' by default, making it safe inside <script type="application/json">.
		if encoded, err := json.Marshal(payload); err == nil {
			htmlStr = strings.Replace(htmlStr, "__ITMC_INITIAL_DATA__", string(encoded), 1)
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(htmlStr))
}

// Middleware & Session Helpers

func (s *Server) isSetupRequired() (bool, error) {
	n, err := s.store.CountAdminCredentials()
	if err != nil {
		return false, err
	}
	return n == 0, nil
}

type userHandler func(w http.ResponseWriter, r *http.Request, user *db.User)
type adminHandler func(w http.ResponseWriter, r *http.Request, sess *db.Session)

func (s *Server) requireUser(next userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(userSessionCookie)
		if err != nil || c.Value == "" {
			writeError(w, http.StatusUnauthorized, "Du måste logga in med Discord")
			return
		}
		sess, err := s.store.GetSession(c.Value, "user")
		if err != nil {
			s.clearCookie(w, userSessionCookie)
			writeError(w, http.StatusUnauthorized, "Din session har gått ut, logga in igen")
			return
		}
		user, err := s.store.GetUserByDiscordID(sess.Subject)
		if err != nil {
			s.clearCookie(w, userSessionCookie)
			writeError(w, http.StatusUnauthorized, "Användaren hittades inte")
			return
		}
		next(w, r, user)
	}
}

func (s *Server) requireAdmin(next adminHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(adminSessionCookie)
		if err != nil || c.Value == "" {
			writeError(w, http.StatusUnauthorized, "Administratörsinloggning krävs")
			return
		}
		sess, err := s.store.GetSession(c.Value, "admin")
		if err != nil {
			s.clearCookie(w, adminSessionCookie)
			writeError(w, http.StatusUnauthorized, "Administratörssessionen har gått ut")
			return
		}
		next(w, r, sess)
	}
}

func (s *Server) setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookiesSecure(),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(maxAge.Seconds()),
	})
}

func (s *Server) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookiesSecure(),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) maybeRefreshMojangAsync(mcUUID string, updatedAt *time.Time) {
	if mcUUID == "" {
		return
	}
	ttl := time.Duration(s.cfg.MojangCacheTTLHours) * time.Hour
	if updatedAt != nil && time.Since(*updatedAt) < ttl {
		return
	}

	s.refreshMu.Lock()
	if _, busy := s.refreshInFlight[mcUUID]; busy {
		s.refreshMu.Unlock()
		return
	}
	s.refreshInFlight[mcUUID] = struct{}{}
	s.refreshMu.Unlock()

	go func() {
		defer func() {
			s.refreshMu.Lock()
			delete(s.refreshInFlight, mcUUID)
			s.refreshMu.Unlock()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		prof, err := s.mojang.LookupUUID(ctx, mcUUID)
		if err != nil {
			if !errors.Is(err, mojang.ErrNotFound) {
				log.Printf("mojang background refresh failed for %s: %v", mcUUID, err)
			}
			return
		}
		_ = s.store.UpdateCachedUsername(prof.UUID, prof.Username, false)
	}()
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	if status >= 400 {
		log.Printf("API error HTTP %d: %s", status, msg)
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
