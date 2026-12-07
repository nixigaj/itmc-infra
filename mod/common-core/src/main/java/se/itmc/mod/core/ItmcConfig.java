package se.itmc.mod.core;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;

/**
 * Minimal, zero-dependency TOML configuration reader/writer for config/itmc.toml.
 */
public final class ItmcConfig {
    public String serverUrl = "wss://itmc.se/ws/server";
    public String apiToken = "";
    public int reconnectInitialSeconds = 3;
    public int reconnectMaxSeconds = 60;
    public String fallbackCacheFile = "itmc-whitelist-cache.json";
    public String kickMessageDefault = "Du har inte åtkomst till den här servern. Registrera dig på itmc.se";
    public boolean allowOps = true;
    public boolean allowVanillaWhitelist = true;

    private static final String DEFAULT_TOML = """
            # ITMC Whitelist Mod Configuration
            # Generera en server-token i adminpanelen på itmc.se och klistra in den nedan.

            server_url = "wss://itmc.se/ws/server"
            api_token = ""

            # Återanslutningsintervall vid tappad WebSocket-anslutning (sekunder)
            reconnect_initial_seconds = 3
            reconnect_max_seconds = 60

            # Lokal cachefil i config-mappen om itmc.se tillfälligt inte kan nås vid uppstart
            fallback_cache_file = "itmc-whitelist-cache.json"

            # Tillåt lokala undantag via ops.json och whitelist.json (behåll white-list=false i server.properties)
            allow_ops = true
            allow_vanilla_whitelist = true

            # Standardmeddelande innan första synken från itmc.se mottagits
            kick_message_default = "Du har inte åtkomst till den här servern. Registrera dig på itmc.se"
            """;

    public static ItmcConfig loadOrCreate(Path configDir) throws IOException {
        Files.createDirectories(configDir);
        Path tomlPath = configDir.resolve("itmc.toml");
        if (!Files.exists(tomlPath)) {
            Files.writeString(tomlPath, DEFAULT_TOML, StandardCharsets.UTF_8);
            return new ItmcConfig();
        }

        ItmcConfig cfg = new ItmcConfig();
        List<String> lines = Files.readAllLines(tomlPath, StandardCharsets.UTF_8);
        for (String rawLine : lines) {
            String line = stripComment(rawLine).trim();
            if (line.isEmpty() || line.startsWith("[")) {
                continue;
            }
            int eq = line.indexOf('=');
            if (eq <= 0) {
                continue;
            }
            String key = line.substring(0, eq).trim();
            String val = line.substring(eq + 1).trim();

            switch (key) {
                case "server_url" -> cfg.serverUrl = unquote(val);
                case "api_token" -> cfg.apiToken = unquote(val);
                case "fallback_cache_file" -> cfg.fallbackCacheFile = unquote(val);
                case "kick_message_default" -> cfg.kickMessageDefault = unquote(val);
                case "reconnect_initial_seconds" -> cfg.reconnectInitialSeconds = parseInt(val, cfg.reconnectInitialSeconds);
                case "reconnect_max_seconds" -> cfg.reconnectMaxSeconds = parseInt(val, cfg.reconnectMaxSeconds);
                case "allow_ops" -> cfg.allowOps = parseBool(val, cfg.allowOps);
                case "allow_vanilla_whitelist" -> cfg.allowVanillaWhitelist = parseBool(val, cfg.allowVanillaWhitelist);
                default -> {
                    // ignore unknown keys
                }
            }
        }
        if (cfg.reconnectInitialSeconds < 1) cfg.reconnectInitialSeconds = 1;
        if (cfg.reconnectMaxSeconds < cfg.reconnectInitialSeconds) cfg.reconnectMaxSeconds = cfg.reconnectInitialSeconds;
        return cfg;
    }

    private static String stripComment(String line) {
        boolean inQuotes = false;
        boolean escaped = false;
        for (int i = 0; i < line.length(); i++) {
            char c = line.charAt(i);
            if (escaped) {
                escaped = false;
                continue;
            }
            if (c == '\\' && inQuotes) {
                escaped = true;
                continue;
            }
            if (c == '"') {
                inQuotes = !inQuotes;
                continue;
            }
            if (c == '#' && !inQuotes) {
                return line.substring(0, i);
            }
        }
        return line;
    }

    private static String unquote(String val) {
        if (val.length() >= 2 && val.startsWith("\"") && val.endsWith("\"")) {
            String inner = val.substring(1, val.length() - 1);
            return inner
                    .replace("\\\"", "\"")
                    .replace("\\\\", "\\")
                    .replace("\\n", "\n");
        }
        if (val.length() >= 2 && val.startsWith("'") && val.endsWith("'")) {
            return val.substring(1, val.length() - 1);
        }
        return val;
    }

    private static int parseInt(String val, int fallback) {
        try {
            return Integer.parseInt(val.trim());
        } catch (NumberFormatException e) {
            return fallback;
        }
    }

    private static boolean parseBool(String val, boolean fallback) {
        String lower = val.trim().toLowerCase();
        if ("true".equals(lower)) return true;
        if ("false".equals(lower)) return false;
        return fallback;
    }
}
