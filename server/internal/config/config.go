package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

type Config struct {
	ListenAddr          string `toml:"listen_addr"`
	DBPath              string `toml:"db_path"`
	PublicURL           string `toml:"public_url"`
	RPID                string `toml:"rp_id"`
	RPName              string `toml:"rp_name"`
	TrustProxy           bool   `toml:"trust_proxy"`
	SecureCookies        *bool  `toml:"secure_cookies"`
	MojangCacheTTLHours  int    `toml:"mojang_cache_ttl_hours"`
	AdminSessionTTLHours int    `toml:"admin_session_ttl_hours"`
	UserSessionTTLHours  int    `toml:"user_session_ttl_hours"`
}

func Default() Config {
	return Config{
		ListenAddr:           ":8080",
		DBPath:               "./data/itmc.db",
		PublicURL:            "http://localhost:8080",
		RPName:               "ITMC",
		TrustProxy:           true,
		MojangCacheTTLHours:  24,
		AdminSessionTTLHours: 168,
		UserSessionTTLHours:  336,
	}
}

func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("read config %q: %w", path, err)
			}
		} else {
			if err := toml.Unmarshal(data, &cfg); err != nil {
				return nil, fmt.Errorf("parse config %q: %w", path, err)
			}
		}
	}

	// Environment overrides for container/systemd convenience
	if v := os.Getenv("ITMC_LISTEN_ADDR"); v != "" {
		cfg.ListenAddr = v
	}
	if v := os.Getenv("ITMC_DB_PATH"); v != "" {
		cfg.DBPath = v
	}
	if v := os.Getenv("ITMC_PUBLIC_URL"); v != "" {
		cfg.PublicURL = v
	}
	if v := os.Getenv("ITMC_RP_ID"); v != "" {
		cfg.RPID = v
	}

	cfg.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	if cfg.PublicURL == "" {
		cfg.PublicURL = "http://localhost:8080"
	}

	u, err := url.Parse(cfg.PublicURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid public_url %q", cfg.PublicURL)
	}

	if cfg.RPID == "" {
		cfg.RPID = u.Hostname()
	}
	if cfg.RPName == "" {
		cfg.RPName = "ITMC"
	}
	if cfg.MojangCacheTTLHours <= 0 {
		cfg.MojangCacheTTLHours = 24
	}
	if cfg.AdminSessionTTLHours <= 0 {
		cfg.AdminSessionTTLHours = 168
	}
	if cfg.UserSessionTTLHours <= 0 {
		cfg.UserSessionTTLHours = 336
	}

	return &cfg, nil
}

func (c *Config) AdminSessionTTL() time.Duration {
	return time.Duration(c.AdminSessionTTLHours) * time.Hour
}

func (c *Config) UserSessionTTL() time.Duration {
	return time.Duration(c.UserSessionTTLHours) * time.Hour
}

func (c *Config) CookiesSecure() bool {
	if c.SecureCookies != nil {
		return *c.SecureCookies
	}
	return strings.HasPrefix(strings.ToLower(c.PublicURL), "https://")
}

func (c *Config) DiscordRedirectURI() string {
	return c.PublicURL + "/api/auth/discord/callback"
}

func (c *Config) WebSocketPublicURL() string {
	if strings.HasPrefix(c.PublicURL, "https://") {
		return "wss://" + strings.TrimPrefix(c.PublicURL, "https://") + "/ws/server"
	}
	return "ws://" + strings.TrimPrefix(c.PublicURL, "http://") + "/ws/server"
}
