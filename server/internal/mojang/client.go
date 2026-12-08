package mojang

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	ErrNotFound        = errors.New("minecraft player not found")
	ErrInvalidUsername = errors.New("invalid minecraft username")
	usernameRegex      = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)
)

type Profile struct {
	UUID     string // Canonical hyphenated lowercase UUID (xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx)
	Username string // Canonical cased username
}

type Client struct {
	http *http.Client
}

func NewClient() *Client {
	return &Client{
		http: &http.Client{Timeout: 8 * time.Second},
	}
}

func FormatUUID(raw string) (string, error) {
	clean := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "-", ""))
	if len(clean) != 32 {
		return "", fmt.Errorf("invalid uuid length: %q", raw)
	}
	for _, r := range clean {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return "", fmt.Errorf("invalid uuid hex: %q", raw)
		}
	}
	return fmt.Sprintf("%s-%s-%s-%s-%s", clean[0:8], clean[8:12], clean[12:16], clean[16:20], clean[20:32]), nil
}

func CompactUUID(uuid string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(uuid), "-", ""))
}

func (c *Client) LookupUsername(ctx context.Context, username string) (*Profile, error) {
	username = strings.TrimSpace(username)
	if !usernameRegex.MatchString(username) {
		return nil, ErrInvalidUsername
	}

	escaped := url.PathEscape(username)
	officialEndpoints := []string{
		"https://api.minecraftservices.com/minecraft/profile/lookup/name/" + escaped,
		"https://api.mojang.com/users/profiles/minecraft/" + escaped,
	}

	var lastErr error
	for _, endpoint := range officialEndpoints {
		prof, err := c.fetchOfficialProfile(ctx, endpoint)
		if err == nil {
			return prof, nil
		}
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNotFound
		}
		lastErr = err
	}

	// Both official Mojang endpoints had a transient error (e.g. 429/5xx/network); fall back to PlayerDB
	prof, err := c.fetchPlayerDBProfile(ctx, escaped)
	if err == nil {
		return prof, nil
	}
	if errors.Is(err, ErrNotFound) {
		return nil, ErrNotFound
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, err
}

func (c *Client) fetchOfficialProfile(ctx context.Context, endpoint string) (*Profile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "itmc.se/1.0")

	resp, err := c.http.Do(req)
	if err != nil {
		log.Printf("mojang GET %s network error: %v", endpoint, err)
		return nil, fmt.Errorf("mojang lookup failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNoContent {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		log.Printf("mojang GET %s -> HTTP %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(body)))
		return nil, fmt.Errorf("mojang api returned status %d", resp.StatusCode)
	}

	var payload struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	formatted, err := FormatUUID(payload.ID)
	if err != nil {
		return nil, err
	}
	return &Profile{
		UUID:     formatted,
		Username: payload.Name,
	}, nil
}

func (c *Client) fetchPlayerDBProfile(ctx context.Context, escapedUsername string) (*Profile, error) {
	endpoint := "https://playerdb.co/api/player/minecraft/" + escapedUsername
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "itmc.se/1.0 (+https://itmc.se)")

	resp, err := c.http.Do(req)
	if err != nil {
		log.Printf("playerdb GET %s network error: %v", endpoint, err)
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		log.Printf("playerdb GET %s -> HTTP %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(body)))
		return nil, fmt.Errorf("playerdb returned status %d", resp.StatusCode)
	}

	var payload struct {
		Success bool   `json:"success"`
		Code    string `json:"code"`
		Data    struct {
			Player struct {
				ID       string `json:"id"`
				Username string `json:"username"`
			} `json:"player"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	if !payload.Success || payload.Data.Player.ID == "" {
		return nil, ErrNotFound
	}
	formatted, err := FormatUUID(payload.Data.Player.ID)
	if err != nil {
		return nil, err
	}
	return &Profile{
		UUID:     formatted,
		Username: payload.Data.Player.Username,
	}, nil
}

func (c *Client) LookupUUID(ctx context.Context, uuid string) (*Profile, error) {
	compact := CompactUUID(uuid)
	if len(compact) != 32 {
		return nil, fmt.Errorf("invalid uuid %q", uuid)
	}

	endpoint := "https://sessionserver.mojang.com/session/minecraft/profile/" + url.PathEscape(compact)
	return c.fetchOfficialProfile(ctx, endpoint)
}
