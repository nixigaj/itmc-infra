package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"itmc.se/server/internal/db"
	"itmc.se/server/internal/discord"
	"itmc.se/server/internal/ntfy"
	"itmc.se/server/internal/version"
	"itmc.se/server/internal/ws"
)

// First-launch FIDO2 / WebAuthn setup

func (s *Server) handleSetupBegin(w http.ResponseWriter, r *http.Request) {
	setupReq, err := s.isSetupRequired()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte kontrollera setup-status")
		return
	}
	if !setupReq {
		writeError(w, http.StatusForbidden, "Första installationen är redan genomförd")
		return
	}

	var body struct {
		Label string `json:"label"`
	}
	_ = decodeJSON(r, &body)
	label := strings.TrimSpace(body.Label)
	if label == "" {
		label = "Primär säkerhetsnyckel"
	}

	challengeID, options, err := s.wa.BeginRegistration(label)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte starta WebAuthn-registrering: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"challenge_id": challengeID,
		"options":      options,
	})
}

func (s *Server) handleSetupFinish(w http.ResponseWriter, r *http.Request) {
	setupReq, err := s.isSetupRequired()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte kontrollera setup-status")
		return
	}
	if !setupReq {
		writeError(w, http.StatusForbidden, "Första installationen är redan genomförd")
		return
	}

	challengeID := r.Header.Get("X-WebAuthn-Challenge")
	if challengeID == "" {
		challengeID = r.URL.Query().Get("challenge_id")
	}
	if challengeID == "" {
		writeError(w, http.StatusBadRequest, "Saknar challenge_id")
		return
	}

	cred, err := s.wa.FinishRegistration(challengeID, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Kunde inte verifiera säkerhetsnyckeln: "+err.Error())
		return
	}

	rawSess, err := s.store.CreateSession("admin", "admin", cred.ID, s.cfg.AdminSessionTTL())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte skapa administratörssession")
		return
	}
	s.setCookie(w, adminSessionCookie, rawSess, s.cfg.AdminSessionTTL())
	_ = s.store.AddAudit("admin", cred.ID, cred.Label, "ADMIN_SETUP_COMPLETE", "", "", "Första FIDO2-nyckeln registrerad")

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"credential": cred,
	})
}

// Admin FIDO2 Login & Logout

func (s *Server) handleAdminLoginBegin(w http.ResponseWriter, r *http.Request) {
	setupReq, err := s.isSetupRequired()
	if err != nil || setupReq {
		writeError(w, http.StatusPreconditionRequired, "Första installationen måste slutföras först")
		return
	}

	challengeID, options, err := s.wa.BeginLogin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte starta inloggning: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"challenge_id": challengeID,
		"options":      options,
	})
}

func (s *Server) handleAdminLoginFinish(w http.ResponseWriter, r *http.Request) {
	challengeID := r.Header.Get("X-WebAuthn-Challenge")
	if challengeID == "" {
		challengeID = r.URL.Query().Get("challenge_id")
	}
	if challengeID == "" {
		writeError(w, http.StatusBadRequest, "Saknar challenge_id")
		return
	}

	credID, err := s.wa.FinishLogin(challengeID, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Verifiering misslyckades: "+err.Error())
		return
	}

	rawSess, err := s.store.CreateSession("admin", "admin", credID, s.cfg.AdminSessionTTL())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte skapa session")
		return
	}
	s.setCookie(w, adminSessionCookie, rawSess, s.cfg.AdminSessionTTL())
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(adminSessionCookie); err == nil && c.Value != "" {
		_ = s.store.DeleteSession(c.Value)
	}
	s.clearCookie(w, adminSessionCookie)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminSessionStatus(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(adminSessionCookie); err == nil && c.Value != "" {
		if sess, err := s.store.GetSession(c.Value, "admin"); err == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"authenticated": true,
				"credential_id": sess.CredentialID,
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

// Admin Overview & Settings

func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	users, _ := s.store.ListUsers()
	guests, _ := s.store.ListAllGuests()
	servers, _ := s.store.ListMCServers()
	guilds, _ := s.store.ListDiscordGuilds()
	uuids, _ := s.store.ListAllowedUUIDs()
	live := s.hub.LiveStatuses()
	journalMode, _ := s.store.JournalMode()

	connectedCount := len(live)
	onlinePlayers := 0
	for _, st := range live {
		onlinePlayers += st.OnlinePlayers
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"version":           version.Version,
		"total_users":       len(users),
		"total_guests":      len(guests),
		"total_whitelisted": len(uuids),
		"total_servers":     len(servers),
		"connected_servers": connectedCount,
		"online_players":    onlinePlayers,
		"total_guilds":      len(guilds),
		"journal_mode":      journalMode,
	})
}

func (s *Server) handleAdminGetSettings(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	dcfg, err := s.store.GetDiscordConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta Discord-konfiguration")
		return
	}
	guilds, err := s.store.ListDiscordGuilds()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta Discord-servrar")
		return
	}
	ncfg, err := s.store.GetNtfyConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta ntfy-konfiguration")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"discord":              dcfg,
		"discord_invite_url":   s.store.GetDiscordInviteURL(),
		"guilds":               guilds,
		"ntfy":                 ncfg,
		"discord_redirect_uri": s.cfg.DiscordRedirectURI(),
		"ws_public_url":        s.cfg.WebSocketPublicURL(),
		"public_url":           s.cfg.PublicURL,
		"max_guests_per_user":  s.store.GetMaxGuestsPerUser(),
		"kick_message":         s.store.GetKickMessageNotListed(),
	})
}

func (s *Server) handleAdminSaveGeneralSettings(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	var body struct {
		MaxGuestsPerUser int    `json:"max_guests_per_user"`
		KickMessage      string `json:"kick_message"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Ogiltig förfrågan")
		return
	}
	if body.MaxGuestsPerUser < 0 || body.MaxGuestsPerUser > 100 {
		writeError(w, http.StatusBadRequest, "Max antal gäster måste vara mellan 0 och 100")
		return
	}
	if err := s.store.SetMaxGuestsPerUser(body.MaxGuestsPerUser); err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte spara max antal gäster")
		return
	}
	if err := s.store.SetKickMessageNotListed(body.KickMessage); err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte spara kick-meddelande")
		return
	}

	// Push updated kick message to all connected MC servers
	s.hub.BroadcastFullSync()
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "UPDATE_GENERAL_SETTINGS", "", "", fmt.Sprintf("max_guests=%d", body.MaxGuestsPerUser))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminSaveDiscordConfig(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	var body struct {
		ClientID     string  `json:"client_id"`
		ClientSecret *string `json:"client_secret"`
		BotToken     *string `json:"bot_token"`
		InviteURL    *string `json:"invite_url"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Ogiltig förfrågan")
		return
	}

	updateSecret := body.ClientSecret != nil && strings.TrimSpace(*body.ClientSecret) != ""
	updateBot := body.BotToken != nil && strings.TrimSpace(*body.BotToken) != ""
	secretVal := ""
	if updateSecret {
		secretVal = *body.ClientSecret
	}
	botVal := ""
	if updateBot {
		botVal = *body.BotToken
	}

	if err := s.store.SaveDiscordConfig(body.ClientID, secretVal, botVal, updateSecret, updateBot); err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte spara Discord-inställningar")
		return
	}
	if body.InviteURL != nil {
		if err := s.store.SetDiscordInviteURL(*body.InviteURL); err != nil {
			writeError(w, http.StatusInternalServerError, "Kunde inte spara inbjudningslänk")
			return
		}
	}
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "UPDATE_DISCORD_CONFIG", "", "", "")

	dcfg, _ := s.store.GetDiscordConfig()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"discord":            dcfg,
		"discord_invite_url": s.store.GetDiscordInviteURL(),
	})
}

func (s *Server) handleAdminSaveNtfyConfig(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	var body struct {
		Enabled    bool    `json:"enabled"`
		ServerURL  string  `json:"server_url"`
		Topic      string  `json:"topic"`
		Token      *string `json:"token"`
		ClearToken bool    `json:"clear_token"`
		Priority   string  `json:"priority"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Ogiltig förfrågan")
		return
	}

	serverURL := strings.TrimSpace(body.ServerURL)
	if serverURL == "" {
		serverURL = "https://ntfy.sh"
	}
	topic := strings.TrimSpace(body.Topic)
	if body.Enabled && topic == "" {
		writeError(w, http.StatusBadRequest, "Ange ett ntfy-topic när notiser är aktiverade")
		return
	}
	prio := strings.TrimSpace(body.Priority)
	if prio != "1" && prio != "2" && prio != "3" && prio != "4" && prio != "5" {
		prio = "3"
	}

	updateToken := body.Token != nil && strings.TrimSpace(*body.Token) != ""
	tokenVal := ""
	if updateToken {
		tokenVal = *body.Token
	}

	if err := s.store.SaveNtfyConfig(body.Enabled, serverURL, topic, tokenVal, prio, updateToken, body.ClearToken); err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte spara ntfy-inställningar")
		return
	}
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "UPDATE_NTFY_CONFIG", "", topic, fmt.Sprintf("enabled=%v url=%s", body.Enabled, serverURL))

	ncfg, _ := s.store.GetNtfyConfig()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ntfy": ncfg})
}

func (s *Server) handleAdminTestNtfy(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	ncfg, err := s.store.GetNtfyConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte läsa ntfy-konfiguration")
		return
	}
	if strings.TrimSpace(ncfg.Topic) == "" {
		writeError(w, http.StatusBadRequest, "Spara ett giltigt topic innan du testar")
		return
	}

	err = s.ntfy.Send(
		r.Context(),
		&ntfy.Config{
			Enabled:   ncfg.Enabled,
			ServerURL: ncfg.ServerURL,
			Topic:     ncfg.Topic,
			Token:     ncfg.Token,
			Priority:  ncfg.Priority,
		},
		"ITMC Testnotis",
		"Detta är en testnotis från ITMC adminpanelen. Nya gästinbjudningar kommer skickas hit.",
		"white_check_mark,video_game",
		s.cfg.PublicURL+"/admin",
	)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    false,
			"error": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Discord Guilds & Test Tools

func (s *Server) handleAdminAddGuild(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	var body struct {
		GuildID string `json:"guild_id"`
		Name    string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Ogiltig förfrågan")
		return
	}
	gid := strings.TrimSpace(body.GuildID)
	if !isDiscordSnowflake(gid) {
		writeError(w, http.StatusBadRequest, "Ogiltigt Server-ID (Guild ID): måste bestå av 17–20 siffror")
		return
	}

	name := strings.TrimSpace(body.Name)
	// Try to auto-resolve server name via Bot token if configured
	if name == "" {
		if dcfg, err := s.store.GetDiscordConfig(); err == nil && dcfg.BotToken != "" {
			if info, err := s.discord.GetGuildInfo(r.Context(), dcfg.BotToken, gid); err == nil && info.Name != "" {
				name = info.Name
			}
		}
	}

	if err := s.store.UpsertDiscordGuild(gid, name); err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte lägga till Discord-server")
		return
	}
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "ADD_DISCORD_GUILD", gid, name, "")

	guilds, _ := s.store.ListDiscordGuilds()
	writeJSON(w, http.StatusOK, map[string]any{"guilds": guilds})
}

func (s *Server) handleAdminDeleteGuild(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	gid := r.PathValue("guildId")
	if err := s.store.DeleteDiscordGuild(gid); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Discord-servern hittades inte")
			return
		}
		writeError(w, http.StatusInternalServerError, "Kunde inte ta bort Discord-server")
		return
	}
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "DELETE_DISCORD_GUILD", gid, "", "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminTestBot(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	dcfg, err := s.store.GetDiscordConfig()
	if err != nil || dcfg.BotToken == "" {
		writeError(w, http.StatusBadRequest, "Ingen Bot-token är sparad ännu")
		return
	}
	bot, err := s.discord.GetBotSelf(r.Context(), dcfg.BotToken)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    false,
			"error": "Bot-token avvisades av Discord: " + err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"bot_id":   bot.ID,
		"username": bot.Username,
	})
}

func (s *Server) handleAdminTestGuilds(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	dcfg, err := s.store.GetDiscordConfig()
	if err != nil || dcfg.BotToken == "" {
		writeError(w, http.StatusBadRequest, "Ingen Bot-token är sparad ännu")
		return
	}
	guilds, err := s.store.ListDiscordGuilds()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta servrar")
		return
	}

	results := make([]discord.GuildCheckResult, 0, len(guilds))
	for _, g := range guilds {
		info, err := s.discord.GetGuildInfo(r.Context(), dcfg.BotToken, g.GuildID)
		if err != nil {
			results = append(results, discord.GuildCheckResult{
				GuildID: g.GuildID,
				Name:    g.Name,
				OK:      false,
				Error:   err.Error(),
			})
			continue
		}
		if info.Name != "" && info.Name != g.Name {
			_ = s.store.UpsertDiscordGuild(g.GuildID, info.Name)
		}
		results = append(results, discord.GuildCheckResult{
			GuildID:     g.GuildID,
			Name:        info.Name,
			OK:          true,
			MemberCount: info.ApproximateMemberCount,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleAdminTestMember(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	var body struct {
		DiscordUserID string `json:"discord_user_id"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.DiscordUserID) == "" {
		writeError(w, http.StatusBadRequest, "Ange ett Discord-användar-ID")
		return
	}
	dcfg, err := s.store.GetDiscordConfig()
	if err != nil || dcfg.BotToken == "" {
		writeError(w, http.StatusBadRequest, "Ingen Bot-token är sparad ännu")
		return
	}
	guilds, err := s.store.ListDiscordGuilds()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta servrar")
		return
	}

	userID := strings.TrimSpace(body.DiscordUserID)
	results := make([]discord.MemberCheckResult, 0, len(guilds))
	allowed := false
	for _, g := range guilds {
		ok, err := s.discord.IsGuildMember(r.Context(), dcfg.BotToken, g.GuildID, userID)
		res := discord.MemberCheckResult{
			GuildID: g.GuildID,
			Name:    g.Name,
			Member:  ok,
		}
		if err != nil {
			res.Error = err.Error()
		}
		if ok {
			allowed = true
		}
		results = append(results, res)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"allowed": allowed,
		"results": results,
	})
}

// MC Servers & Token Rotation & Test Tools

func (s *Server) handleAdminListServers(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	servers, err := s.store.ListMCServers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta Minecraft-servrar")
		return
	}
	live := s.hub.LiveStatuses()

	type serverView struct {
		db.MCServer
		Live *ws.ServerLiveStatus `json:"live"`
	}
	out := make([]serverView, 0, len(servers))
	for _, srv := range servers {
		v := serverView{MCServer: srv}
		if st, ok := live[srv.ID]; ok {
			stCopy := st
			v.Live = &stCopy
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"servers":       out,
		"ws_public_url": s.cfg.WebSocketPublicURL(),
	})
}

func (s *Server) handleAdminCreateServer(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Ogiltig förfrågan")
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "Ange ett namn på Minecraft-servern")
		return
	}

	srv, token, err := s.store.CreateMCServer(body.Name, body.Description)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte skapa serverinstans")
		return
	}
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "CREATE_MC_SERVER", srv.ID, srv.Name, "")

	writeJSON(w, http.StatusCreated, map[string]any{
		"server":        srv,
		"token":         token,
		"ws_public_url": s.cfg.WebSocketPublicURL(),
	})
}

func (s *Server) handleAdminRotateServer(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	id := r.PathValue("id")
	srv, token, err := s.store.RotateMCServerToken(id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Servern hittades inte")
			return
		}
		writeError(w, http.StatusInternalServerError, "Kunde inte rotera token")
		return
	}
	s.hub.DisconnectServer(id, "token rotated")
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "ROTATE_MC_TOKEN", srv.ID, srv.Name, "")

	writeJSON(w, http.StatusOK, map[string]any{
		"server":        srv,
		"token":         token,
		"ws_public_url": s.cfg.WebSocketPublicURL(),
	})
}

func (s *Server) handleAdminDeleteServer(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	id := r.PathValue("id")
	srv, err := s.store.GetMCServerByID(id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Servern hittades inte")
			return
		}
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta server")
		return
	}
	if err := s.store.DeleteMCServer(id); err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte ta bort server")
		return
	}
	s.hub.DisconnectServer(id, "server deleted")
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "DELETE_MC_SERVER", srv.ID, srv.Name, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminSyncServer(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	id := r.PathValue("id")
	if err := s.hub.SyncServer(id); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminPingServer(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	id := r.PathValue("id")
	rtt, err := s.hub.PingServer(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"latency_ms": rtt.Milliseconds(),
	})
}

// Admin Passkeys / Hardware Keys

func (s *Server) handleAdminListPasskeys(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	creds, err := s.store.ListAdminCredentials()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta säkerhetsnycklar")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkeys": creds})
}

func (s *Server) handleAdminAddPasskeyBegin(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	var body struct {
		Label string `json:"label"`
	}
	_ = decodeJSON(r, &body)
	label := strings.TrimSpace(body.Label)
	if label == "" {
		label = "Säkerhetsnyckel"
	}

	challengeID, options, err := s.wa.BeginRegistration(label)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte starta registrering: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge_id": challengeID,
		"options":      options,
	})
}

func (s *Server) handleAdminAddPasskeyFinish(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	challengeID := r.Header.Get("X-WebAuthn-Challenge")
	if challengeID == "" {
		challengeID = r.URL.Query().Get("challenge_id")
	}
	if challengeID == "" {
		writeError(w, http.StatusBadRequest, "Saknar challenge_id")
		return
	}

	cred, err := s.wa.FinishRegistration(challengeID, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Kunde inte registrera säkerhetsnyckel: "+err.Error())
		return
	}
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "ADD_ADMIN_PASSKEY", cred.ID, cred.Label, "")
	writeJSON(w, http.StatusCreated, map[string]any{"credential": cred})
}

func (s *Server) handleAdminDeletePasskey(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	id := r.PathValue("id")
	err := s.store.DeleteAdminCredential(id)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrLastAdminKey):
			writeError(w, http.StatusBadRequest, "Du kan inte ta bort den sista säkerhetsnyckeln (minst 1 måste finnas kvar)")
		case errors.Is(err, db.ErrNotFound):
			writeError(w, http.StatusNotFound, "Säkerhetsnyckeln hittades inte")
		default:
			writeError(w, http.StatusInternalServerError, "Kunde inte ta bort säkerhetsnyckel")
		}
		return
	}
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "DELETE_ADMIN_PASSKEY", id, "", "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Admin Whitelist Management & Audit Log

func (s *Server) handleAdminListPlayers(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	users, err := s.store.ListUsers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta användare")
		return
	}
	guests, err := s.store.ListAllGuests()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta gäster")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users":  users,
		"guests": guests,
	})
}

func (s *Server) handleAdminClearUserMC(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	discordID := r.PathValue("discordId")
	user, err := s.store.GetUserByDiscordID(discordID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Användaren hittades inte")
		return
	}
	oldUUID, err := s.store.SetUserMinecraft(discordID, "", "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte ta bort åtkomst")
		return
	}
	if oldUUID != "" {
		s.hub.BroadcastRevoke(oldUUID, "Din åtkomst togs bort av en administratör")
		_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "ADMIN_REMOVE_USER_MC", oldUUID, user.MCUsername, "Discord: "+user.DiscordUsername)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminDeleteGuest(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	id := r.PathValue("id")
	guest, err := s.store.DeleteGuest(id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Gästen hittades inte")
			return
		}
		writeError(w, http.StatusInternalServerError, "Kunde inte ta bort gäst")
		return
	}
	s.hub.BroadcastRevoke(guest.MCUUID, "Din åtkomst togs bort av en administratör")
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "ADMIN_REMOVE_GUEST", guest.MCUUID, guest.MCUsername, "Program: "+guest.Programme)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminRefreshMojang(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	uuid := r.PathValue("uuid")
	prof, err := s.mojang.LookupUUID(r.Context(), uuid)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Kunde inte hämta profil från Mojang: "+err.Error())
		return
	}
	if err := s.store.UpdateCachedUsername(prof.UUID, prof.Username, false); err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte uppdatera databasen")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"uuid":     prof.UUID,
		"username": prof.Username,
	})
}

func (s *Server) handleAdminAuditLog(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	entries, err := s.store.ListAudit(200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta händelselogg")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func isDiscordSnowflake(s string) bool {
	if len(s) < 17 || len(s) > 20 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
