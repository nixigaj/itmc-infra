# ITMC — Uppsala IT Minecraft Whitelist

Självhostad åtkomsthantering (`itmc.se`) med Go-backend (true C SQLite i WAL-läge, statisk musl-binär), svenskt React + shadcn/ui-gränssnitt, FIDO2/WebAuthn-admininloggning och realtidssynkade Fabric + NeoForge-moddar över WebSocket.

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

## Containerbygge (Podman → GHCR)

`Containerfile` bygger frontend + statisk musl Go-binär (true C SQLite) i en minimal `scratch`-image (`linux/amd64` och `linux/arm64`).

```bash
# Bygg x86_64-image lokalt med Podman
podman build --platform linux/amd64 -t ghcr.io/nixigaj/itmc-infra:latest -f Containerfile .

# Logga in mot GHCR via gh CLI och pusha
gh auth token | podman login ghcr.io -u nixigaj --password-stdin
podman push ghcr.io/nixigaj/itmc-infra:latest
```

*(Alternativt kör `make container-push` för manuell push.)*

## Släppa ny version (Git-tag → GHCR + Mod-release)

GitHub Actions (`.github/workflows/container.yml`) bygger och publicerar `ghcr.io/nixigaj/itmc-infra` (`linux/amd64` + `linux/arm64`) **enbart** när en ny versionstagg pushas.

Kör release-skriptet (committa dina kodändringar först):

```bash
./scripts/release.sh 0.3.0
# eller: make release V=0.3.0
```

Skriptet uppdaterar `VERSION` och alla versionsfiler, gör en release-commit, skapar + pushar taggen (vilket triggar GHCR-bygget), bygger alla 4 Minecraft-moddarna (`1.21.1` & `26.3`, Fabric & NeoForge) och skapar en GitHub Release med JAR-filerna via `gh`.

När GitHub Actions-bygget är klart, uppdatera containern på servern:

```bash
podman auto-update
# eller manuellt:
podman pull ghcr.io/nixigaj/itmc-infra:latest && systemctl --user restart itmc.service
```

## Driftsättning med Rootless Podman Quadlet

1. Skapa kataloger och din konfigurationsfil på servern:

```bash
mkdir -p ~/.config/itmc ~/.local/share/itmc/data
cp server.example.toml ~/.config/itmc/server.toml
```

Se till att `db_path = "/data/itmc.db"` och `listen_addr = ":8080"` i `~/.config/itmc/server.toml` (samt `public_url = "https://itmc.se"`).

2. Skapa Quadlet-filen `~/.config/containers/systemd/itmc.container`:

```ini
[Unit]
Description=ITMC Whitelist Web Server (itmc.se)
After=network-online.target
Wants=network-online.target

[Container]
Image=ghcr.io/nixigaj/itmc-infra:latest
ContainerName=itmc
AutoUpdate=registry

# Exponera enbart mot localhost (sätt Caddy/Nginx framför för TLS)
PublishPort=127.0.0.1:8080:8080

# Mappa nuvarande rootless-användare så filrättigheter på /data stämmer
UserNS=keep-id:uid=65532,gid=65532

# Konfiguration (read-only) och persistent SQLite WAL-katalog
Volume=%h/.config/itmc/server.toml:/config/server.toml:ro,Z
Volume=%h/.local/share/itmc/data:/data:Z

# Härdning
ReadOnly=true
NoNewPrivileges=true
DropCapability=ALL

[Service]
Restart=always
RestartSec=5
TimeoutStartSec=30

[Install]
WantedBy=default.target
```

3. Ladda om systemd för din användare och starta tjänsten:

```bash
systemctl --user daemon-reload
systemctl --user enable --now itmc.service
# (Valfritt) Låt rootless-tjänster köra vidare även när du inte är inloggad via SSH:
loginctl enable-linger "$USER"
```

4. Peka din reverse proxy (t.ex. Caddy) för `itmc.se` mot `127.0.0.1:8080` — Caddy proxar både HTTPS och WebSocket (`/ws/server`) automatiskt.

5. Besök `https://itmc.se` för att registrera din första FIDO2-säkerhetsnyckel, följ den inbyggda guiden under **Discord** i adminpanelen, och skapa därefter server-tokens under **MC-servrar** för dina Fabric/NeoForge-instanser.
