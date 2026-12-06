package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"itmc.se/server/internal/auth"
	"itmc.se/server/internal/config"
	"itmc.se/server/internal/db"
	"itmc.se/server/internal/ws"
)

func newTestEnv(t *testing.T) (*Server, *db.Store, *ws.Hub) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	store, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	cfg := config.Default()
	cfg.DBPath = dbPath
	cfg.PublicURL = "http://localhost:8080"
	cfg.RPID = "localhost"

	wa, err := auth.NewWebAuthnManager(&cfg, store)
	if err != nil {
		t.Fatalf("webauthn: %v", err)
	}
	hub := ws.NewHub(store)
	srv, err := NewServer(&cfg, store, wa, hub)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return srv, store, hub
}

func TestSQLiteWALAndBootstrap(t *testing.T) {
	srv, store, _ := newTestEnv(t)

	mode, err := store.JournalMode()
	if err != nil {
		t.Fatalf("journal mode: %v", err)
	}
	if strings.ToLower(mode) != "wal" {
		t.Fatalf("expected WAL journal mode, got %q", mode)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var boot map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &boot); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if boot["setup_required"] != true {
		t.Fatalf("expected setup_required=true on first launch, got %v", boot["setup_required"])
	}
}

func TestPasskeyMinimumOneEnforced(t *testing.T) {
	_, store, _ := newTestEnv(t)

	if _, err := store.AddAdminCredential("key-1", "YubiKey 1", `{}`); err != nil {
		t.Fatalf("add key-1: %v", err)
	}
	if err := store.DeleteAdminCredential("key-1"); err != db.ErrLastAdminKey {
		t.Fatalf("expected ErrLastAdminKey, got %v", err)
	}
	if _, err := store.AddAdminCredential("key-2", "YubiKey 2", `{}`); err != nil {
		t.Fatalf("add key-2: %v", err)
	}
	if err := store.DeleteAdminCredential("key-1"); err != nil {
		t.Fatalf("expected delete key-1 to succeed when 2 keys exist, got %v", err)
	}
	if err := store.DeleteAdminCredential("key-2"); err != db.ErrLastAdminKey {
		t.Fatalf("expected ErrLastAdminKey for last remaining key, got %v", err)
	}
}

func TestWebSocketSyncAndInstantRevoke(t *testing.T) {
	srv, store, hub := newTestEnv(t)

	// Seed a user and guest
	if _, err := store.UpsertDiscordUser("111", "alice", "Alice", ""); err != nil {
		t.Fatalf("upsert user: %v", err)
	}
	aliceUUID := "069a79f4-44e9-4726-a5be-fca90e38aaf5"
	if _, err := store.SetUserMinecraft("111", aliceUUID, "Notch"); err != nil {
		t.Fatalf("set mc: %v", err)
	}
	guestUUID := "853c80ef-3c37-49fd-aa49-938b674adae6"
	if _, err := store.AddGuest("111", guestUUID, "jeb_", "Datavetenskap", false); err != nil {
		t.Fatalf("add guest: %v", err)
	}

	// Create MC server token
	mcSrv, rawToken, err := store.CreateMCServer("ATM10", "Modded")
	if err != nil {
		t.Fatalf("create mc server: %v", err)
	}

	ts := httptest.NewServer(srv)
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/server"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + rawToken}},
	})
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	// 1. Expect initial SYNC_FULL with both UUIDs
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read initial sync: %v", err)
	}
	var msg ws.OutgoingMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("unmarshal sync: %v", err)
	}
	if msg.Type != "SYNC_FULL" || len(msg.UUIDs) != 2 {
		t.Fatalf("expected SYNC_FULL with 2 uuids, got %+v", msg)
	}

	// 2. Send PLAYER_SEEN and verify cached username updates
	seenPayload, _ := json.Marshal(ws.IncomingMessage{
		Type:     "PLAYER_SEEN",
		UUID:     aliceUUID,
		Username: "NotchRenamed",
	})
	if err := conn.Write(ctx, websocket.MessageText, seenPayload); err != nil {
		t.Fatalf("write PLAYER_SEEN: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	u, err := store.GetUserByDiscordID("111")
	if err != nil || u.MCUsername != "NotchRenamed" {
		t.Fatalf("expected username updated via PLAYER_SEEN, got %+v (err=%v)", u, err)
	}

	// 3. Broadcast REVOKE and verify instant delivery
	hub.BroadcastRevoke(guestUUID, "Removed by sponsor")
	_, data, err = conn.Read(ctx)
	if err != nil {
		t.Fatalf("read revoke: %v", err)
	}
	var revoke ws.OutgoingMessage
	if err := json.Unmarshal(data, &revoke); err != nil {
		t.Fatalf("unmarshal revoke: %v", err)
	}
	if revoke.Type != "REVOKE" || revoke.UUID != guestUUID {
		t.Fatalf("expected REVOKE for %s, got %+v", guestUUID, revoke)
	}

	// 4. Verify live status reports connected
	live := hub.LiveStatuses()
	if st, ok := live[mcSrv.ID]; !ok || !st.Connected {
		t.Fatalf("expected server %s connected in live statuses", mcSrv.ID)
	}
}

func TestHomeMarkdownRenderingAndSanitization(t *testing.T) {
	srv, store, _ := newTestEnv(t)

	if err := store.SetHomeMarkdown("# Hej ITMC\n\n![Bild](/uploads/test.webp)\n\n<script>alert(1)</script>"); err != nil {
		t.Fatalf("set markdown: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/home", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !strings.Contains(resp.HTML, "<h1") || !strings.Contains(resp.HTML, `src="/uploads/test.webp"`) {
		t.Fatalf("expected rendered heading and image, got %q", resp.HTML)
	}
	if strings.Contains(resp.HTML, "<script") {
		t.Fatalf("expected script tag to be stripped, got %q", resp.HTML)
	}
}
