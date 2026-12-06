package se.itmc.mod.core;

import java.util.Collection;
import java.util.UUID;

/**
 * Minimal platform abstraction implemented by Fabric and NeoForge entrypoints.
 */
public interface PlatformBridge {
    String loaderName();
    String minecraftVersion();
    String modVersion();

    void logInfo(String message);
    void logWarn(String message);
    void logError(String message, Throwable error);

    /**
     * Execute a task safely on the Minecraft server's main thread.
     */
    void runOnServerThread(Runnable task);

    /**
     * Kick an online player by UUID. Always called on the Minecraft server main thread.
     */
    void kickPlayer(UUID uuid, String reason);

    /**
     * Return UUIDs of all currently online players. Always called on the Minecraft server main thread.
     */
    Collection<UUID> getOnlinePlayerUUIDs();

    /**
     * Returns true if an online player is locally allowed via ops.json or vanilla whitelist.json.
     * Always called on the Minecraft server main thread.
     */
    boolean isBypassed(UUID uuid, boolean allowOps, boolean allowVanillaWhitelist);
}
