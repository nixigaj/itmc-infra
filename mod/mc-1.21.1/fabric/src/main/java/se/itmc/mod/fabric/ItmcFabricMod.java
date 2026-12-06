package se.itmc.mod.fabric;

import net.fabricmc.api.DedicatedServerModInitializer;
import net.fabricmc.fabric.api.event.lifecycle.v1.ServerLifecycleEvents;
import net.fabricmc.fabric.api.networking.v1.ServerPlayConnectionEvents;
import net.fabricmc.loader.api.FabricLoader;
import net.minecraft.network.chat.Component;
import net.minecraft.server.MinecraftServer;
import net.minecraft.server.level.ServerPlayer;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import se.itmc.mod.core.ItmcWhitelistService;
import se.itmc.mod.core.PlatformBridge;

import java.io.IOException;
import java.nio.file.Path;
import java.util.Collection;
import java.util.List;
import java.util.UUID;

public final class ItmcFabricMod implements DedicatedServerModInitializer {
    private static final Logger LOGGER = LoggerFactory.getLogger("itmc-whitelist");
    private static final String MOD_VERSION = FabricLoader.getInstance()
            .getModContainer("itmc_whitelist")
            .map(c -> c.getMetadata().getVersion().getFriendlyString())
            .orElse("0.1.0");
    private static final String MC_VERSION = "1.21.1";

    private volatile MinecraftServer server;
    private volatile ItmcWhitelistService service;

    @Override
    public void onInitializeServer() {
        ServerLifecycleEvents.SERVER_STARTING.register(srv -> {
            this.server = srv;
            Path configDir = FabricLoader.getInstance().getConfigDir();
            try {
                this.service = new ItmcWhitelistService(configDir, new FabricBridge());
                this.service.start();
            } catch (IOException e) {
                LOGGER.error("ITMC: Kunde inte initiera konfiguration", e);
            }
        });

        ServerLifecycleEvents.SERVER_STOPPING.register(srv -> {
            ItmcWhitelistService s = this.service;
            if (s != null) {
                s.stop();
            }
            this.server = null;
        });

        ServerPlayConnectionEvents.JOIN.register((handler, sender, srv) -> {
            ItmcWhitelistService s = this.service;
            if (s == null) return;
            ServerPlayer player = handler.getPlayer();
            UUID uuid = player.getUUID();
            if (!s.isAllowed(uuid) && !isLocalBypass(srv, player, s.allowOps(), s.allowVanillaWhitelist())) {
                handler.disconnect(Component.literal(s.getKickMessage()));
                return;
            }
            String username = player.getGameProfile().getName();
            int online = srv.getPlayerList().getPlayerCount() + 1;
            s.onPlayerJoined(uuid, username, online);
        });

        ServerPlayConnectionEvents.DISCONNECT.register((handler, srv) -> {
            ItmcWhitelistService s = this.service;
            if (s == null) return;
            int online = Math.max(0, srv.getPlayerList().getPlayerCount() - 1);
            s.onPlayerLeft(online);
        });
    }

    private final class FabricBridge implements PlatformBridge {
        @Override public String loaderName() { return "Fabric"; }
        @Override public String minecraftVersion() { return MC_VERSION; }
        @Override public String modVersion() { return MOD_VERSION; }
        @Override public void logInfo(String message) { LOGGER.info(message); }
        @Override public void logWarn(String message) { LOGGER.warn(message); }
        @Override public void logError(String message, Throwable error) { LOGGER.error(message, error); }

        @Override
        public void runOnServerThread(Runnable task) {
            MinecraftServer srv = server;
            if (srv != null) {
                srv.execute(task);
            }
        }

        @Override
        public void kickPlayer(UUID uuid, String reason) {
            MinecraftServer srv = server;
            if (srv == null) return;
            ServerPlayer player = srv.getPlayerList().getPlayer(uuid);
            if (player != null) {
                player.connection.disconnect(Component.literal(reason));
            }
        }

        @Override
        public Collection<UUID> getOnlinePlayerUUIDs() {
            MinecraftServer srv = server;
            if (srv == null) return List.of();
            return srv.getPlayerList().getPlayers().stream()
                    .map(ServerPlayer::getUUID)
                    .toList();
        }

        @Override
        public boolean isBypassed(UUID uuid, boolean allowOps, boolean allowVanillaWhitelist) {
            MinecraftServer srv = server;
            if (srv == null || (!allowOps && !allowVanillaWhitelist)) return false;
            ServerPlayer player = srv.getPlayerList().getPlayer(uuid);
            if (player == null) return false;
            return isLocalBypass(srv, player, allowOps, allowVanillaWhitelist);
        }
    }

    private static boolean isLocalBypass(MinecraftServer srv, ServerPlayer player, boolean allowOps, boolean allowVanillaWhitelist) {
        var profile = player.getGameProfile();
        if (allowOps && srv.getPlayerList().isOp(profile)) return true;
        if (allowVanillaWhitelist && srv.getPlayerList().getWhiteList().isWhiteListed(profile)) return true;
        return false;
    }
}
