package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"itmc.se/server/internal/db"
	"itmc.se/server/internal/discord"
	"itmc.se/server/internal/mojang"
	"itmc.se/server/internal/ntfy"
)

func (s *Server) buildBootstrap(r *http.Request) (map[string]any, error) {
	setupReq, err := s.isSetupRequired()
	if err != nil {
		return nil, err
	}

	dcfg, _ := s.store.GetDiscordConfig()
	guilds, _ := s.store.ListDiscordGuilds()
	discordReady := dcfg != nil && dcfg.ClientID != "" && dcfg.ClientSecretSet && dcfg.BotTokenSet && len(guilds) > 0

	adminLoggedIn := false
	if c, err := r.Cookie(adminSessionCookie); err == nil && c.Value != "" {
		if _, err := s.store.GetSession(c.Value, "admin"); err == nil {
			adminLoggedIn = true
		}
	}

	userLoggedIn := false
	if c, err := r.Cookie(userSessionCookie); err == nil && c.Value != "" {
		if _, err := s.store.GetSession(c.Value, "user"); err == nil {
			userLoggedIn = true
		}
	}

	return map[string]any{
		"setup_required":     setupReq,
		"discord_configured": discordReady,
		"admin_logged_in":    adminLoggedIn,
		"user_logged_in":     userLoggedIn,
		"public_url":         s.cfg.PublicURL,
		"rp_id":              s.cfg.RPID,
		"max_guests":         s.store.GetMaxGuestsPerUser(),
	}, nil
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	boot, err := s.buildBootstrap(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte läsa systemstatus")
		return
	}
	writeJSON(w, http.StatusOK, boot)
}

// Discord OAuth2 flow

func (s *Server) handleDiscordLogin(w http.ResponseWriter, r *http.Request) {
	setupReq, err := s.isSetupRequired()
	if err != nil || setupReq {
		http.Redirect(w, r, "/?error=setup_required", http.StatusFound)
		return
	}

	dcfg, err := s.store.GetDiscordConfig()
	if err != nil || dcfg.ClientID == "" || !dcfg.ClientSecretSet || !dcfg.BotTokenSet {
		http.Redirect(w, r, "/konto?error=discord_not_configured", http.StatusFound)
		return
	}

	guilds, err := s.store.ListDiscordGuilds()
	if err != nil || len(guilds) == 0 {
		http.Redirect(w, r, "/konto?error=discord_no_guilds", http.StatusFound)
		return
	}

	state, err := db.RandomToken(24)
	if err != nil {
		http.Error(w, "state error", http.StatusInternalServerError)
		return
	}
	s.setCookie(w, oauthStateCookie, state, 10*time.Minute)

	authURL := discord.AuthorizeURL(dcfg.ClientID, s.cfg.DiscordRedirectURI(), state)
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Server) handleDiscordCallback(w http.ResponseWriter, r *http.Request) {
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		http.Redirect(w, r, "/konto?error="+url.QueryEscape("discord_denied"), http.StatusFound)
		return
	}

	stateCookie, err := r.Cookie(oauthStateCookie)
	s.clearCookie(w, oauthStateCookie)
	if err != nil || stateCookie.Value == "" || stateCookie.Value != r.URL.Query().Get("state") {
		http.Redirect(w, r, "/konto?error=invalid_state", http.StatusFound)
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Redirect(w, r, "/konto?error=missing_code", http.StatusFound)
		return
	}

	dcfg, err := s.store.GetDiscordConfig()
	if err != nil || dcfg.ClientID == "" || dcfg.ClientSecret == "" || dcfg.BotToken == "" {
		http.Redirect(w, r, "/konto?error=discord_not_configured", http.StatusFound)
		return
	}

	accessToken, err := s.discord.ExchangeCode(r.Context(), dcfg.ClientID, dcfg.ClientSecret, s.cfg.DiscordRedirectURI(), code)
	if err != nil {
		http.Redirect(w, r, "/konto?error=discord_exchange_failed", http.StatusFound)
		return
	}

	dcUser, err := s.discord.GetOAuthUser(r.Context(), accessToken)
	if err != nil {
		http.Redirect(w, r, "/konto?error=discord_user_failed", http.StatusFound)
		return
	}

	guilds, err := s.store.ListDiscordGuilds()
	if err != nil || len(guilds) == 0 {
		http.Redirect(w, r, "/konto?error=discord_no_guilds", http.StatusFound)
		return
	}

	// Check membership across all configured Discord servers (presence in ANY single one allows login)
	allowed := false
	for _, g := range guilds {
		ok, err := s.discord.IsGuildMember(r.Context(), dcfg.BotToken, g.GuildID, dcUser.ID)
		if err != nil {
			continue
		}
		if ok {
			allowed = true
			break
		}
	}

	if !allowed {
		http.Redirect(w, r, "/konto?error=not_in_guild", http.StatusFound)
		return
	}

	if _, err := s.store.UpsertDiscordUser(dcUser.ID, dcUser.Username, dcUser.GlobalName, dcUser.Avatar); err != nil {
		http.Redirect(w, r, "/konto?error=server_error", http.StatusFound)
		return
	}

	rawSess, err := s.store.CreateSession("user", dcUser.ID, "", s.cfg.UserSessionTTL())
	if err != nil {
		http.Redirect(w, r, "/konto?error=server_error", http.StatusFound)
		return
	}
	s.setCookie(w, userSessionCookie, rawSess, s.cfg.UserSessionTTL())
	http.Redirect(w, r, "/konto", http.StatusFound)
}

func (s *Server) handleUserLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(userSessionCookie); err == nil && c.Value != "" {
		_ = s.store.DeleteSession(c.Value)
	}
	s.clearCookie(w, userSessionCookie)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Authenticated User Portal endpoints

func (s *Server) handleGetMe(w http.ResponseWriter, r *http.Request, user *db.User) {
	guests, err := s.store.ListGuestsBySponsor(user.DiscordID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta gästlista")
		return
	}

	// Trigger stale-while-revalidate background Mojang lookups if needed
	s.maybeRefreshMojangAsync(user.MCUUID, user.MCUsernameUpdatedAt)
	for i := range guests {
		ts := guests[i].MCUsernameUpdatedAt
		s.maybeRefreshMojangAsync(guests[i].MCUUID, &ts)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user":               user,
		"guests":             guests,
		"max_guests":         s.store.GetMaxGuestsPerUser(),
		"discord_invite_url": s.store.GetDiscordInviteURL(),
	})
}

func (s *Server) handleSetMyMinecraft(w http.ResponseWriter, r *http.Request, user *db.User) {
	var body struct {
		Username string `json:"username"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Ogiltig förfrågan")
		return
	}

	prof, err := s.mojang.LookupUsername(r.Context(), body.Username)
	if err != nil {
		switch {
		case errors.Is(err, mojang.ErrInvalidUsername):
			writeError(w, http.StatusBadRequest, "Ogiltigt Minecraft-användarnamn (3–16 tecken, bokstäver, siffror och _)")
		case errors.Is(err, mojang.ErrNotFound):
			writeError(w, http.StatusNotFound, "Minecraft-kontot hittades inte hos Mojang")
		default:
			writeError(w, http.StatusServiceUnavailable, "Kunde inte kontakta Mojangs API just nu, försök igen")
		}
		return
	}

	oldUUID, err := s.store.SetUserMinecraft(user.DiscordID, prof.UUID, prof.Username)
	if err != nil {
		if errors.Is(err, db.ErrUUIDAlreadyClaimed) {
			writeError(w, http.StatusConflict, "Det här Minecraft-kontot är redan registrerat av någon annan")
			return
		}
		writeError(w, http.StatusInternalServerError, "Kunde inte spara Minecraft-konto")
		return
	}

	if oldUUID != "" && oldUUID != prof.UUID {
		s.hub.BroadcastRevoke(oldUUID, "Ditt registrerade Minecraft-konto ändrades på itmc.se")
	}
	s.hub.BroadcastAllow(prof.UUID, prof.Username)

	actorName := user.DiscordGlobalName
	if actorName == "" {
		actorName = user.DiscordUsername
	}
	_ = s.store.AddAudit("user", user.DiscordID, actorName, "SET_SELF_MC", prof.UUID, prof.Username, fmt.Sprintf("Tidigare UUID: %s", oldUUID))

	updated, _ := s.store.GetUserByDiscordID(user.DiscordID)
	writeJSON(w, http.StatusOK, map[string]any{"user": updated})
}

func (s *Server) handleDeleteMyMinecraft(w http.ResponseWriter, r *http.Request, user *db.User) {
	oldUUID, err := s.store.SetUserMinecraft(user.DiscordID, "", "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte ta bort Minecraft-konto")
		return
	}
	if oldUUID != "" {
		s.hub.BroadcastRevoke(oldUUID, "Du tog bort åtkomsten för ditt Minecraft-konto på itmc.se")
		actorName := user.DiscordGlobalName
		if actorName == "" {
			actorName = user.DiscordUsername
		}
		_ = s.store.AddAudit("user", user.DiscordID, actorName, "REMOVE_SELF_MC", oldUUID, user.MCUsername, "")
	}
	updated, _ := s.store.GetUserByDiscordID(user.DiscordID)
	writeJSON(w, http.StatusOK, map[string]any{"user": updated})
}

func (s *Server) handleAddGuest(w http.ResponseWriter, r *http.Request, user *db.User) {
	var body struct {
		Username       string `json:"username"`
		Programme      string `json:"programme"`
		IsAlumni       bool   `json:"is_alumni"`
		PledgeAccepted bool   `json:"pledge_accepted"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Ogiltig förfrågan")
		return
	}

	if !body.PledgeAccepted {
		writeError(w, http.StatusBadRequest, "Du måste bekräfta försäkran innan du kan lägga till en gäst")
		return
	}
	programme := strings.TrimSpace(body.Programme)
	if len(programme) < 2 || len(programme) > 120 {
		writeError(w, http.StatusBadRequest, "Ange vilket program personen går eller har gått vid Uppsala universitet")
		return
	}

	existing, err := s.store.ListGuestsBySponsor(user.DiscordID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte kontrollera gästgräns")
		return
	}
	maxGuests := s.store.GetMaxGuestsPerUser()
	if len(existing) >= maxGuests {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Du har nått maxgränsen på %d gäster", maxGuests))
		return
	}

	prof, err := s.mojang.LookupUsername(r.Context(), body.Username)
	if err != nil {
		switch {
		case errors.Is(err, mojang.ErrInvalidUsername):
			writeError(w, http.StatusBadRequest, "Ogiltigt Minecraft-användarnamn (3–16 tecken, bokstäver, siffror och _)")
		case errors.Is(err, mojang.ErrNotFound):
			writeError(w, http.StatusNotFound, "Minecraft-kontot hittades inte hos Mojang")
		default:
			writeError(w, http.StatusServiceUnavailable, "Kunde inte kontakta Mojangs API just nu, försök igen")
		}
		return
	}

	guest, err := s.store.AddGuest(user.DiscordID, prof.UUID, prof.Username, programme, body.IsAlumni)
	if err != nil {
		if errors.Is(err, db.ErrUUIDAlreadyClaimed) {
			writeError(w, http.StatusConflict, "Det här Minecraft-kontot har redan åtkomst")
			return
		}
		writeError(w, http.StatusInternalServerError, "Kunde inte lägga till gäst")
		return
	}

	s.hub.BroadcastAllow(guest.MCUUID, guest.MCUsername)

	actorName := user.DiscordGlobalName
	if actorName == "" {
		actorName = user.DiscordUsername
	}
	alumniText := "Nuvarande"
	if guest.IsAlumni {
		alumniText = "Alumn"
	}
	_ = s.store.AddAudit("user", user.DiscordID, actorName, "ADD_GUEST", guest.MCUUID, guest.MCUsername, fmt.Sprintf("%s (%s)", guest.Programme, alumniText))

	// Send async ntfy push notification if enabled
	s.notifyGuestGrantedAsync(user, guest)

	writeJSON(w, http.StatusCreated, map[string]any{"guest": guest})
}

func (s *Server) notifyGuestGrantedAsync(sponsor *db.User, guest *db.Guest) {
	ncfg, err := s.store.GetNtfyConfig()
	if err != nil || ncfg == nil || !ncfg.Enabled || strings.TrimSpace(ncfg.Topic) == "" {
		return
	}

	sponsorName := sponsor.DiscordGlobalName
	if sponsorName == "" {
		sponsorName = sponsor.DiscordUsername
	}
	statusText := "Nuvarande student/doktorand/forskare"
	if guest.IsAlumni {
		statusText = "Alumn"
	}

	title := fmt.Sprintf("Ny gäst på ITMC: %s", guest.MCUsername)
	body := fmt.Sprintf(
		"Gäst: %s (%s)\nProgram: %s (%s)\nVärd (IT): %s (@%s)\nFörsäkran godkänd: %s",
		guest.MCUsername,
		guest.MCUUID,
		guest.Programme,
		statusText,
		sponsorName,
		sponsor.DiscordUsername,
		guest.PledgeAcceptedAt.Local().Format("2006-01-02 15:04:05"),
	)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := s.ntfy.Send(
			ctx,
			&ntfy.Config{
				Enabled:   ncfg.Enabled,
				ServerURL: ncfg.ServerURL,
				Topic:     ncfg.Topic,
				Token:     ncfg.Token,
				Priority:  ncfg.Priority,
			},
			title,
			body,
			"bust_in_silhouette,video_game",
			s.cfg.PublicURL+"/admin",
		)
		if err != nil {
			log.Printf("ntfy guest notification failed: %v", err)
		}
	}()
}

func (s *Server) handleDeleteGuest(w http.ResponseWriter, r *http.Request, user *db.User) {
	id := r.PathValue("id")
	guest, err := s.store.GetGuestByID(id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Gästen hittades inte")
			return
		}
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta gäst")
		return
	}
	if guest.SponsorDiscordID != user.DiscordID {
		writeError(w, http.StatusForbidden, "Du kan bara ta bort gäster du själv har lagt till")
		return
	}

	if _, err := s.store.DeleteGuest(id); err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte ta bort gäst")
		return
	}

	s.hub.BroadcastRevoke(guest.MCUUID, "Din inbjudan togs bort av din värd på itmc.se")

	actorName := user.DiscordGlobalName
	if actorName == "" {
		actorName = user.DiscordUsername
	}
	_ = s.store.AddAudit("user", user.DiscordID, actorName, "REMOVE_GUEST", guest.MCUUID, guest.MCUsername, guest.Programme)

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
