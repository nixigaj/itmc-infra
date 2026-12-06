package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	apiBase   = "https://discord.com/api/v10"
	userAgent = "DiscordBot (https://itmc.se, 1.0)"
)

var (
	ErrNotInGuild   = errors.New("user is not a member of any configured discord server")
	ErrUnauthorized = errors.New("discord rejected credentials")
)

type Client struct {
	http *http.Client
}

func NewClient() *Client {
	return &Client{
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

type UserInfo struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
	Avatar     string `json:"avatar"`
	Bot        bool   `json:"bot,omitempty"`
}

type GuildInfo struct {
	ID                       string `json:"id"`
	Name                     string `json:"name"`
	ApproximateMemberCount   int    `json:"approximate_member_count"`
	ApproximatePresenceCount int    `json:"approximate_presence_count"`
}

type GuildCheckResult struct {
	GuildID     string `json:"guild_id"`
	Name        string `json:"name"`
	OK          bool   `json:"ok"`
	MemberCount int    `json:"member_count,omitempty"`
	Error       string `json:"error,omitempty"`
}

type MemberCheckResult struct {
	GuildID string `json:"guild_id"`
	Name    string `json:"name"`
	Member  bool   `json:"member"`
	Error   string `json:"error,omitempty"`
}

func AuthorizeURL(clientID, redirectURI, state string) string {
	v := url.Values{}
	v.Set("client_id", clientID)
	v.Set("redirect_uri", redirectURI)
	v.Set("response_type", "code")
	// Privacy-preserving: only request 'identify', NEVER 'guilds'!
	// Guild membership is checked server-side by the bot against configured guilds only.
	v.Set("scope", "identify")
	v.Set("state", state)
	return "https://discord.com/oauth2/authorize?" + v.Encode()
}

func (c *Client) ExchangeCode(ctx context.Context, clientID, clientSecret, redirectURI, code string) (string, error) {
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+"/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "itmc.se/1.0")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("discord token exchange failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("discord token exchange status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		return "", err
	}
	if tok.AccessToken == "" {
		return "", errors.New("empty access_token from discord")
	}
	return tok.AccessToken, nil
}

func (c *Client) GetOAuthUser(ctx context.Context, accessToken string) (*UserInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/users/@me", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("User-Agent", "itmc.se/1.0")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("discord /users/@me returned %d", resp.StatusCode)
	}
	var u UserInfo
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return nil, err
	}
	return &u, nil
}

func (c *Client) GetBotSelf(ctx context.Context, botToken string) (*UserInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/users/@me", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bot "+botToken)
	req.Header.Set("User-Agent", "itmc.se/1.0")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("discord bot /users/@me returned %d", resp.StatusCode)
	}
	var u UserInfo
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return nil, err
	}
	return &u, nil
}

func (c *Client) GetGuildInfo(ctx context.Context, botToken, guildID string) (*GuildInfo, error) {
	endpoint := fmt.Sprintf("%s/guilds/%s?with_counts=true", apiBase, url.PathEscape(guildID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bot "+botToken)
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		log.Printf("discord GET %s -> HTTP 401 Unauthorized", endpoint)
		return nil, ErrUnauthorized
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		log.Printf("discord GET %s -> HTTP %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(body)))
		return nil, fmt.Errorf("boten har inte åtkomst till servern (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		log.Printf("discord GET %s -> HTTP %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(body)))
		return nil, fmt.Errorf("discord API svarade med HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var g GuildInfo
	if err := json.NewDecoder(resp.Body).Decode(&g); err != nil {
		return nil, err
	}
	return &g, nil
}

func (c *Client) IsGuildMember(ctx context.Context, botToken, guildID, userID string) (bool, error) {
	endpoint := fmt.Sprintf("%s/guilds/%s/members/%s", apiBase, url.PathEscape(guildID), url.PathEscape(userID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bot "+botToken)
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		log.Printf("discord GET %s error: %v", endpoint, err)
		return false, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	case http.StatusUnauthorized:
		log.Printf("discord GET %s -> HTTP 401 Unauthorized", endpoint)
		return false, ErrUnauthorized
	case http.StatusForbidden:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		log.Printf("discord GET %s -> HTTP 403: %s", endpoint, strings.TrimSpace(string(body)))
		return false, fmt.Errorf("boten saknar behörighet i server %s (HTTP 403): %s", guildID, strings.TrimSpace(string(body)))
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		log.Printf("discord GET %s -> HTTP %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(body)))
		return false, fmt.Errorf("discord API svarade med HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
}
