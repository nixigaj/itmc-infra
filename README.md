# ITMC — Uppsala IT Minecraft Whitelist

Självhostad vitlistetjänst (`itmc.se`) med Go-backend (true C SQLite i WAL-läge, statisk musl-binär), svenskt React + shadcn/ui-gränssnitt, FIDO2/WebAuthn-admininloggning och realtidssynkade Fabric + NeoForge-moddar över WebSocket.

## Funktioner

- **Integritetsvänlig Discord-verifiering**: OAuth2 begär enbart `identify` (ser aldrig användarens övriga servrar). Medlemskap verifieras serverside via Discord-bot mot en eller flera konfigurerade Discord-servrar (medlemskap i minst en ger åtkomst).
- **Eget Minecraft-konto + Gäster**: Verifieras mot Mojangs API (UUID som sanning) med *stale-while-revalidate* och live-uppdatering via `PLAYER_SEEN` från Minecraft-servern. Gäster kräver program vid Uppsala universitet, alumn/nuvarande-status och godkänd försäkran.
- **Första uppstart med FIDO2/WebAuthn**: Vid första besöket registreras en hårdvarunyckel/passkey (t.ex. YubiKey) för adminåtkomst. Fler nycklar kan läggas till i adminpanelen och tas bort så länge minst 1 finns kvar.
- **Multi-server WebSocket**: Stöd för flera Minecraft-servrar samtidigt (t.ex. ATM10 på 1.21.1 + Vanilla på 26.3) med individuell token-generering/rotation, ping-test och omedelbar kick vid borttagning/ändring.
- **Svenskt UI & tema**: shadcn/ui med Minecraft-grön accent anpassad för tillgänglig kontrast i ljust och mörkt läge samt `System / Ljust / Mörkt`-väljare i sidfoten som följer `prefers-color-scheme` i realtid.

## Bygga

```bash
# Bygg frontend + statisk musl x86_64-binär
make web
make server-amd64

# På (eller för) arm64 Linux (använder musl-gcc eller zig cc -target aarch64-linux-musl)
make server-arm64

# Bygg Fabric + NeoForge-moddar för MC 1.21.1 och 26.3
make mods
```

## Driftsättning

1. Kopiera `server.example.toml` till `server.toml` och ange `public_url = "https://itmc.se"`, `listen_addr` och `db_path`.
2. Starta `./dist/itmc-server-linux-amd64 -config server.toml` bakom en reverse proxy med HTTPS (t.ex. Caddy).
3. Besök `https://itmc.se` för att registrera din första FIDO2-säkerhetsnyckel.
4. Följ den inbyggda guiden under **Discord** i adminpanelen för att koppla din Discord-bot och godkända Discord-servrar.
5. Skapa en serverinstans under **MC-servrar**, lägg in mod-JAR:en i Minecraft-serverns `mods/`-mapp och klistra in genererad `config/itmc.toml`.
