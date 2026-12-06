package se.itmc.mod.core;

import com.google.gson.Gson;
import com.google.gson.GsonBuilder;
import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.WebSocket;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Duration;
import java.util.Collection;
import java.util.HashSet;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionStage;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;

/**
 * Core WebSocket whitelist client shared across Fabric and NeoForge (MC 1.21.1 and 26.3).
 */
public final class ItmcWhitelistService {
    private static final Gson GSON = new GsonBuilder().create();

    private final Path configDir;
    private final PlatformBridge bridge;
    private final ItmcConfig config;
    private final Path cachePath;

    private final Set<UUID> allowedUUIDs = ConcurrentHashMap.newKeySet();
    private final AtomicReference<String> kickMessage = new AtomicReference<>();
    private final AtomicReference<WebSocket> activeSocket = new AtomicReference<>();
    private final AtomicBoolean running = new AtomicBoolean(false);
    private final AtomicInteger reconnectDelaySeconds = new AtomicInteger(3);

    private final ScheduledExecutorService scheduler = Executors.newSingleThreadScheduledExecutor(r -> {
        Thread t = new Thread(r, "itmc-ws-client");
        t.setDaemon(true);
        return t;
    });

    private final HttpClient httpClient = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(10))
            .build();

    public ItmcWhitelistService(Path configDir, PlatformBridge bridge) throws IOException {
        this.configDir = configDir;
        this.bridge = bridge;
        this.config = ItmcConfig.loadOrCreate(configDir);
        this.cachePath = configDir.resolve(config.fallbackCacheFile);
        this.kickMessage.set(config.kickMessageDefault);
        this.reconnectDelaySeconds.set(config.reconnectInitialSeconds);
        loadFallbackCache();
    }

    public void start() {
        if (!running.compareAndSet(false, true)) {
            return;
        }
        if (config.apiToken == null || config.apiToken.isBlank()) {
            bridge.logWarn("ITMC: api_token saknas i config/itmc.toml! Konfigurera en server-token från adminpanelen på itmc.se.");
            return;
        }
        bridge.logInfo("ITMC v" + bridge.modVersion() + ": Ansluter till " + config.serverUrl + " (" + bridge.loaderName() + " " + bridge.minecraftVersion() + ")");
        scheduler.execute(this::connectNow);
    }

    public void stop() {
        running.set(false);
        WebSocket ws = activeSocket.getAndSet(null);
        if (ws != null) {
            try {
                ws.sendClose(WebSocket.NORMAL_CLOSURE, "server stopping").get(2, TimeUnit.SECONDS);
            } catch (Exception ignored) {
                ws.abort();
            }
        }
        scheduler.shutdownNow();
    }

    public boolean isAllowed(UUID uuid) {
        return uuid != null && allowedUUIDs.contains(uuid);
    }

    public String getKickMessage() {
        String msg = kickMessage.get();
        return (msg == null || msg.isBlank()) ? config.kickMessageDefault : msg;
    }

    public void onPlayerJoined(UUID uuid, String username, int onlineCount) {
        JsonObject seen = new JsonObject();
        seen.addProperty("type", "PLAYER_SEEN");
        seen.addProperty("uuid", uuid.toString());
        seen.addProperty("username", username);
        sendJson(seen);
        sendStatus(onlineCount);
    }

    public void onPlayerLeft(int onlineCount) {
        sendStatus(onlineCount);
    }

    private void sendStatus(int onlineCount) {
        JsonObject status = new JsonObject();
        status.addProperty("type", "STATUS");
        status.addProperty("loader", bridge.loaderName());
        status.addProperty("minecraft_version", bridge.minecraftVersion());
        status.addProperty("mod_version", bridge.modVersion());
        status.addProperty("online_players", onlineCount);
        sendJson(status);
    }

    private void sendHello() {
        bridge.runOnServerThread(() -> {
            int count = bridge.getOnlinePlayerUUIDs().size();
            JsonObject hello = new JsonObject();
            hello.addProperty("type", "HELLO");
            hello.addProperty("loader", bridge.loaderName());
            hello.addProperty("minecraft_version", bridge.minecraftVersion());
            hello.addProperty("mod_version", bridge.modVersion());
            hello.addProperty("online_players", count);
            sendJson(hello);
        });
    }

    private void sendJson(JsonObject obj) {
        WebSocket ws = activeSocket.get();
        if (ws != null && !ws.isOutputClosed()) {
            ws.sendText(GSON.toJson(obj), true);
        }
    }

    private void connectNow() {
        if (!running.get()) {
            return;
        }
        try {
            URI uri = URI.create(config.serverUrl);
            httpClient.newWebSocketBuilder()
                    .header("Authorization", "Bearer " + config.apiToken)
                    .connectTimeout(Duration.ofSeconds(10))
                    .buildAsync(uri, new SocketListener())
                    .whenComplete((ws, err) -> {
                        if (err != null) {
                            bridge.logWarn("ITMC: WebSocket-anslutning misslyckades: " + err.getMessage());
                            scheduleReconnect();
                            return;
                        }
                        activeSocket.set(ws);
                        reconnectDelaySeconds.set(config.reconnectInitialSeconds);
                        bridge.logInfo("ITMC: Ansluten till vitlisteservern!");
                        sendHello();
                    });
        } catch (Exception e) {
            bridge.logError("ITMC: Ogiltig server_url i config/itmc.toml", e);
            scheduleReconnect();
        }
    }

    private void scheduleReconnect() {
        if (!running.get()) {
            return;
        }
        int delay = reconnectDelaySeconds.getAndUpdate(cur -> Math.min(cur * 2, config.reconnectMaxSeconds));
        bridge.logInfo("ITMC: Försöker återansluta om " + delay + " sekunder...");
        try {
            scheduler.schedule(this::connectNow, delay, TimeUnit.SECONDS);
        } catch (Exception ignored) {
            // scheduler shutting down
        }
    }

    private void handleMessage(String raw) {
        try {
            JsonObject msg = JsonParser.parseString(raw).getAsJsonObject();
            String type = msg.has("type") ? msg.get("type").getAsString().toUpperCase() : "";

            switch (type) {
                case "SYNC_FULL" -> {
                    Set<UUID> next = new HashSet<>();
                    if (msg.has("uuids") && msg.get("uuids").isJsonArray()) {
                        JsonArray arr = msg.getAsJsonArray("uuids");
                        for (JsonElement el : arr) {
                            parseUUID(el.getAsString(), next);
                        }
                    }
                    if (msg.has("kick_message") && !msg.get("kick_message").isJsonNull()) {
                        String km = msg.get("kick_message").getAsString();
                        if (!km.isBlank()) {
                            kickMessage.set(km);
                        }
                    }
                    allowedUUIDs.clear();
                    allowedUUIDs.addAll(next);
                    saveFallbackCache();
                    bridge.logInfo("ITMC: Synkade vitlista (" + allowedUUIDs.size() + " spelare)");

                    // Kick any currently online players who are no longer whitelisted
                    bridge.runOnServerThread(() -> {
                        Collection<UUID> online = bridge.getOnlinePlayerUUIDs();
                        for (UUID id : online) {
                            if (!allowedUUIDs.contains(id)) {
                                bridge.kickPlayer(id, getKickMessage());
                            }
                        }
                    });
                }
                case "ALLOW" -> {
                    if (msg.has("uuid")) {
                        UUID id = UUID.fromString(msg.get("uuid").getAsString());
                        allowedUUIDs.add(id);
                        saveFallbackCache();
                    }
                }
                case "REVOKE" -> {
                    if (msg.has("uuid")) {
                        UUID id = UUID.fromString(msg.get("uuid").getAsString());
                        allowedUUIDs.remove(id);
                        saveFallbackCache();
                        String reason = msg.has("reason") && !msg.get("reason").isJsonNull()
                                ? msg.get("reason").getAsString()
                                : getKickMessage();
                        bridge.runOnServerThread(() -> bridge.kickPlayer(id, reason));
                    }
                }
                case "PING" -> {
                    JsonObject pong = new JsonObject();
                    pong.addProperty("type", "PONG");
                    if (msg.has("nonce")) {
                        pong.addProperty("nonce", msg.get("nonce").getAsString());
                    }
                    sendJson(pong);
                }
                default -> {
                    // ignore unknown message types
                }
            }
        } catch (Exception e) {
            bridge.logWarn("ITMC: Kunde inte tolka meddelande från servern: " + e.getMessage());
        }
    }

    private static void parseUUID(String raw, Set<UUID> dst) {
        try {
            dst.add(UUID.fromString(raw.trim()));
        } catch (IllegalArgumentException ignored) {
        }
    }

    private void loadFallbackCache() {
        if (!Files.exists(cachePath)) {
            return;
        }
        try {
            String content = Files.readString(cachePath, StandardCharsets.UTF_8);
            JsonObject obj = JsonParser.parseString(content).getAsJsonObject();
            if (obj.has("uuids") && obj.get("uuids").isJsonArray()) {
                for (JsonElement el : obj.getAsJsonArray("uuids")) {
                    parseUUID(el.getAsString(), allowedUUIDs);
                }
            }
            if (obj.has("kick_message") && !obj.get("kick_message").isJsonNull()) {
                String km = obj.get("kick_message").getAsString();
                if (!km.isBlank()) {
                    kickMessage.set(km);
                }
            }
            bridge.logInfo("ITMC: Läste in " + allowedUUIDs.size() + " spelare från lokal cachefil.");
        } catch (Exception e) {
            bridge.logWarn("ITMC: Kunde inte läsa lokal cachefil: " + e.getMessage());
        }
    }

    private void saveFallbackCache() {
        try {
            Files.createDirectories(configDir);
            JsonObject obj = new JsonObject();
            obj.addProperty("kick_message", getKickMessage());
            JsonArray arr = new JsonArray();
            for (UUID id : allowedUUIDs) {
                arr.add(id.toString());
            }
            obj.add("uuids", arr);
            Files.writeString(cachePath, GSON.toJson(obj), StandardCharsets.UTF_8);
        } catch (Exception e) {
            bridge.logWarn("ITMC: Kunde inte spara lokal cachefil: " + e.getMessage());
        }
    }

    private final class SocketListener implements WebSocket.Listener {
        private final StringBuilder buffer = new StringBuilder();

        @Override
        public void onOpen(WebSocket webSocket) {
            webSocket.request(1);
        }

        @Override
        public CompletionStage<?> onText(WebSocket webSocket, CharSequence data, boolean last) {
            buffer.append(data);
            if (last) {
                String full = buffer.toString();
                buffer.setLength(0);
                handleMessage(full);
            }
            webSocket.request(1);
            return CompletableFuture.completedFuture(null);
        }

        @Override
        public CompletionStage<?> onClose(WebSocket webSocket, int statusCode, String reason) {
            activeSocket.compareAndSet(webSocket, null);
            bridge.logWarn("ITMC: WebSocket stängdes (" + statusCode + "): " + reason);
            scheduleReconnect();
            return CompletableFuture.completedFuture(null);
        }

        @Override
        public void onError(WebSocket webSocket, Throwable error) {
            activeSocket.compareAndSet(webSocket, null);
            bridge.logWarn("ITMC: WebSocket-fel: " + error.getMessage());
            scheduleReconnect();
        }
    }
}
