package ntfy

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Config struct {
	Enabled   bool   `json:"enabled"`
	ServerURL string `json:"server_url"`
	Topic     string `json:"topic"`
	Token     string `json:"-"`
	TokenSet  bool   `json:"token_set"`
	Priority  string `json:"priority"`
}

type Client struct {
	http *http.Client
}

func NewClient() *Client {
	return &Client{
		http: &http.Client{Timeout: 8 * time.Second},
	}
}

func (c *Client) Send(ctx context.Context, cfg *Config, title, body, tags, clickURL string) error {
	if cfg == nil {
		return fmt.Errorf("ntfy-konfiguration saknas")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.ServerURL), "/")
	topic := strings.Trim(strings.TrimSpace(cfg.Topic), "/")
	if baseURL == "" || topic == "" {
		return fmt.Errorf("server-URL och topic måste anges")
	}

	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("ogiltig ntfy server-URL: %q", baseURL)
	}

	endpoint := baseURL + "/" + url.PathEscape(topic)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	req.Header.Set("User-Agent", "itmc.se/1.0")
	if title != "" {
		req.Header.Set("Title", title)
	}
	if tags != "" {
		req.Header.Set("Tags", tags)
	}
	if clickURL != "" {
		req.Header.Set("Click", clickURL)
	}
	prio := strings.TrimSpace(cfg.Priority)
	if prio == "" {
		prio = "3"
	}
	req.Header.Set("Priority", prio)
	if strings.TrimSpace(cfg.Token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.Token))
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("kunde inte nå ntfy-servern: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("ntfy svarade med HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}
