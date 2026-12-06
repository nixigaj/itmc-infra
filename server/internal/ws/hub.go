package ws

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"itmc.se/server/internal/db"
	"itmc.se/server/internal/mojang"
)

type OutgoingMessage struct {
	Type        string   `json:"type"`
	UUIDs       []string `json:"uuids,omitempty"`
	UUID        string   `json:"uuid,omitempty"`
	Username    string   `json:"username,omitempty"`
	Reason      string   `json:"reason,omitempty"`
	KickMessage string   `json:"kick_message,omitempty"`
	Nonce       string   `json:"nonce,omitempty"`
}

type IncomingMessage struct {
	Type             string `json:"type"`
	UUID             string `json:"uuid,omitempty"`
	Username         string `json:"username,omitempty"`
	Loader           string `json:"loader,omitempty"`
	MinecraftVersion string `json:"minecraft_version,omitempty"`
	ModVersion       string `json:"mod_version,omitempty"`
	OnlinePlayers    int    `json:"online_players,omitempty"`
	Nonce            string `json:"nonce,omitempty"`
}

type ServerLiveStatus struct {
	ServerID         string     `json:"server_id"`
	Connected        bool       `json:"connected"`
	RemoteAddr       string     `json:"remote_addr,omitempty"`
	Loader           string     `json:"loader,omitempty"`
	MinecraftVersion string     `json:"minecraft_version,omitempty"`
	ModVersion       string     `json:"mod_version,omitempty"`
	OnlinePlayers    int        `json:"online_players"`
	ConnectedAt      *time.Time `json:"connected_at,omitempty"`
	LastHeartbeatAt  *time.Time `json:"last_heartbeat_at,omitempty"`
}

type clientConn struct {
	serverID         string
	serverName       string
	conn             *websocket.Conn
	send             chan []byte
	remoteAddr       string
	loader           string
	minecraftVersion string
	modVersion       string
	onlinePlayers    int
	connectedAt      time.Time
	lastHeartbeatAt  time.Time
	cancel           context.CancelFunc

	pingMu      sync.Mutex
	pingWaiters map[string]chan time.Time
}

type Hub struct {
	store *db.Store

	mu      sync.RWMutex
	clients map[string]*clientConn // serverID -> active connection
}

func NewHub(store *db.Store) *Hub {
	return &Hub{
		store:   store,
		clients: make(map[string]*clientConn),
	}
}

func (h *Hub) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	token := extractBearerToken(r)
	if token == "" {
		http.Error(w, "missing authorization token", http.StatusUnauthorized)
		return
	}

	srv, err := h.store.AuthenticateMCServerToken(token)
	if err != nil {
		http.Error(w, "invalid server token", http.StatusUnauthorized)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // Authenticated via Bearer token, not browser cookies
	})
	if err != nil {
		log.Printf("ws accept error for %s: %v", srv.Name, err)
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	now := time.Now().UTC()
	cc := &clientConn{
		serverID:        srv.ID,
		serverName:      srv.Name,
		conn:            conn,
		send:            make(chan []byte, 64),
		remoteAddr:      r.RemoteAddr,
		connectedAt:     now,
		lastHeartbeatAt: now,
		cancel:          cancel,
		pingWaiters:     make(map[string]chan time.Time),
	}

	// Replace any previous connection for the same server ID
	h.mu.Lock()
	if old, exists := h.clients[srv.ID]; exists {
		old.cancel()
		_ = old.conn.Close(websocket.StatusGoingAway, "replaced by new connection")
	}
	h.clients[srv.ID] = cc
	h.mu.Unlock()

	_ = h.store.TouchMCServerConnected(srv.ID)
	log.Printf("MC server connected: %s (%s) from %s", srv.Name, srv.ID, r.RemoteAddr)

	defer func() {
		cancel()
		h.mu.Lock()
		if cur, ok := h.clients[srv.ID]; ok && cur == cc {
			delete(h.clients, srv.ID)
		}
		h.mu.Unlock()
		_ = conn.Close(websocket.StatusNormalClosure, "")
		log.Printf("MC server disconnected: %s (%s)", srv.Name, srv.ID)
	}()

	// Immediately send full whitelist snapshot
	if err := h.enqueueFullSync(cc); err != nil {
		log.Printf("failed to queue initial sync for %s: %v", srv.Name, err)
		return
	}

	// Writer goroutine + periodic WS ping
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-cc.send:
				if !ok {
					return
				}
				wctx, wcancel := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Write(wctx, websocket.MessageText, msg)
				wcancel()
				if err != nil {
					cancel()
					return
				}
			case <-ticker.C:
				pctx, pcancel := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Ping(pctx)
				pcancel()
				if err != nil {
					cancel()
					return
				}
				h.mu.Lock()
				cc.lastHeartbeatAt = time.Now().UTC()
				h.mu.Unlock()
			}
		}
	}()

	// Reader loop
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var msg IncomingMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		h.handleIncoming(cc, msg)
	}
}

func (h *Hub) handleIncoming(cc *clientConn, msg IncomingMessage) {
	now := time.Now().UTC()
	h.mu.Lock()
	cc.lastHeartbeatAt = now
	h.mu.Unlock()

	switch strings.ToUpper(msg.Type) {
	case "HELLO", "STATUS":
		h.mu.Lock()
		if msg.Loader != "" {
			cc.loader = msg.Loader
		}
		if msg.MinecraftVersion != "" {
			cc.minecraftVersion = msg.MinecraftVersion
		}
		if msg.ModVersion != "" {
			cc.modVersion = msg.ModVersion
		}
		cc.onlinePlayers = msg.OnlinePlayers
		h.mu.Unlock()

	case "PLAYER_SEEN":
		if msg.UUID != "" && msg.Username != "" {
			if formatted, err := mojang.FormatUUID(msg.UUID); err == nil {
				_ = h.store.UpdateCachedUsername(formatted, msg.Username, true)
			}
		}

	case "PONG":
		if msg.Nonce != "" {
			cc.pingMu.Lock()
			if ch, ok := cc.pingWaiters[msg.Nonce]; ok {
				select {
				case ch <- time.Now():
				default:
				}
				delete(cc.pingWaiters, msg.Nonce)
			}
			cc.pingMu.Unlock()
		}
	}
}

func (h *Hub) enqueueFullSync(cc *clientConn) error {
	uuids, err := h.store.ListAllowedUUIDs()
	if err != nil {
		return err
	}
	msg := OutgoingMessage{
		Type:        "SYNC_FULL",
		UUIDs:       uuids,
		KickMessage: h.store.GetKickMessageNotListed(),
	}
	return enqueueJSON(cc, msg)
}

func enqueueJSON(cc *clientConn, msg OutgoingMessage) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	select {
	case cc.send <- data:
		return nil
	default:
		// Slow consumer; drop and force reconnect
		cc.cancel()
		return errors.New("server send queue full")
	}
}

func (h *Hub) BroadcastAllow(uuid, username string) {
	msg := OutgoingMessage{
		Type:     "ALLOW",
		UUID:     uuid,
		Username: username,
	}
	h.broadcast(msg)
}

func (h *Hub) BroadcastRevoke(uuid, reason string) {
	if reason == "" {
		reason = "Du har tagits bort från vitlistan på itmc.se"
	}
	msg := OutgoingMessage{
		Type:   "REVOKE",
		UUID:   uuid,
		Reason: reason,
	}
	h.broadcast(msg)
}

func (h *Hub) BroadcastFullSync() {
	uuids, err := h.store.ListAllowedUUIDs()
	if err != nil {
		return
	}
	msg := OutgoingMessage{
		Type:        "SYNC_FULL",
		UUIDs:       uuids,
		KickMessage: h.store.GetKickMessageNotListed(),
	}
	h.broadcast(msg)
}

func (h *Hub) broadcast(msg OutgoingMessage) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, cc := range h.clients {
		_ = enqueueJSON(cc, msg)
	}
}

func (h *Hub) DisconnectServer(serverID, reason string) {
	h.mu.Lock()
	cc, ok := h.clients[serverID]
	if ok {
		delete(h.clients, serverID)
	}
	h.mu.Unlock()
	if ok {
		cc.cancel()
		_ = cc.conn.Close(websocket.StatusPolicyViolation, reason)
	}
}

func (h *Hub) SyncServer(serverID string) error {
	h.mu.RLock()
	cc, ok := h.clients[serverID]
	h.mu.RUnlock()
	if !ok {
		return errors.New("servern är inte ansluten")
	}
	return h.enqueueFullSync(cc)
}

func (h *Hub) PingServer(ctx context.Context, serverID string) (time.Duration, error) {
	h.mu.RLock()
	cc, ok := h.clients[serverID]
	h.mu.RUnlock()
	if !ok {
		return 0, errors.New("servern är inte ansluten")
	}

	nonce, err := db.RandomID()
	if err != nil {
		return 0, err
	}
	ch := make(chan time.Time, 1)
	cc.pingMu.Lock()
	cc.pingWaiters[nonce] = ch
	cc.pingMu.Unlock()

	defer func() {
		cc.pingMu.Lock()
		delete(cc.pingWaiters, nonce)
		cc.pingMu.Unlock()
	}()

	start := time.Now()
	if err := enqueueJSON(cc, OutgoingMessage{Type: "PING", Nonce: nonce}); err != nil {
		return 0, err
	}

	select {
	case end := <-ch:
		return end.Sub(start), nil
	case <-time.After(5 * time.Second):
		return 0, errors.New("timeout: inget svar från Minecraft-servern inom 5s")
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func (h *Hub) LiveStatuses() map[string]ServerLiveStatus {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make(map[string]ServerLiveStatus, len(h.clients))
	for id, cc := range h.clients {
		connAt := cc.connectedAt
		hbAt := cc.lastHeartbeatAt
		out[id] = ServerLiveStatus{
			ServerID:         id,
			Connected:        true,
			RemoteAddr:       cc.remoteAddr,
			Loader:           cc.loader,
			MinecraftVersion: cc.minecraftVersion,
			ModVersion:       cc.modVersion,
			OnlinePlayers:    cc.onlinePlayers,
			ConnectedAt:      &connAt,
			LastHeartbeatAt:  &hbAt,
		}
	}
	return out
}

func extractBearerToken(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return strings.TrimSpace(authHeader[7:])
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}
