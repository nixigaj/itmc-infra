package se.itmc.mod.neoforge;

import net.minecraft.network.chat.Component;
import net.minecraft.server.MinecraftServer;
import net.minecraft.server.level.ServerPlayer;
import net.neoforged.bus.api.SubscribeEvent;
import net.neoforged.fml.ModList;
import net.neoforged.fml.common.Mod;
import net.neoforged.fml.loading.FMLPaths;
import net.neoforged.neoforge.common.NeoForge;
import net.neoforged.neoforge.event.entity.player.PlayerEvent;
import net.neoforged.neoforge.event.server.ServerStartingEvent;
import net.neoforged.neoforge.event.server.ServerStoppingEvent;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import se.itmc.mod.core.ItmcWhitelistService;
import se.itmc.mod.core.PlatformBridge;

import java.io.IOException;
import java.nio.file.Path;
import java.util.Collection;
import java.util.List;
import java.util.UUID;

@Mod("itmc_whitelist")
public final class ItmcNeoForgeMod {
    private static final Logger LOGGER = LoggerFactory.getLogger("itmc-whitelist");
    private static final String MOD_VERSION = ModList.get()
            .getModContainerById("itmc_whitelist")
            .map(c -> c.getModInfo().getVersion().toString())
            .orElse("0.1.0");
    private static final String MC_VERSION = "1.21.1";

    private volatile MinecraftServer server;
    private volatile ItmcWhitelistService service;

    public ItmcNeoForgeMod() {
        NeoForge.EVENT_BUS.register(this);
    }

    @SubscribeEvent
    public void onServerStarting(ServerStartingEvent event) {
        this.server = event.getServer();
        Path configDir = FMLPaths.CONFIGDIR.get();
        try {
            this.service = new ItmcWhitelistService(configDir, new NeoForgeBridge());
            this.service.start();
        } catch (IOException e) {
            LOGGER.error("ITMC: Kunde inte initiera konfiguration", e);
        }
    }

    @SubscribeEvent
    public void onServerStopping(ServerStoppingEvent event) {
        ItmcWhitelistService s = this.service;
        if (s != null) {
            s.stop();
        }
        this.server = null;
    }

    @SubscribeEvent
    public void onPlayerLoggedIn(PlayerEvent.PlayerLoggedInEvent event) {
        ItmcWhitelistService s = this.service;
        MinecraftServer srv = this.server;
        if (s == null || srv == null) return;
        if (!(event.getEntity() instanceof ServerPlayer player)) return;

        UUID uuid = player.getUUID();
        if (!s.isAllowed(uuid) && !isLocalBypass(srv, player, s.allowOps(), s.allowVanillaWhitelist())) {
            player.connection.disconnect(Component.literal(s.getKickMessage()));
            return;
        }
        String username = player.getGameProfile().getName();
        s.onPlayerJoined(uuid, username, srv.getPlayerList().getPlayerCount());
    }

    @SubscribeEvent
    public void onPlayerLoggedOut(PlayerEvent.PlayerLoggedOutEvent event) {
        ItmcWhitelistService s = this.service;
        MinecraftServer srv = this.server;
        if (s == null || srv == null) return;
        int online = Math.max(0, srv.getPlayerList().getPlayerCount() - 1);
        s.onPlayerLeft(online);
    }

    private final class NeoForgeBridge implements PlatformBridge {
        @Override public String loaderName() { return "NeoForge"; }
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
