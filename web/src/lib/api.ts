export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export async function apiFetch<T>(
  path: string,
  init: RequestInit = {}
): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  const res = await fetch(path, {
    ...init,
    headers,
    credentials: "same-origin",
  });
  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = text;
    }
  }
  if (!res.ok) {
    const msg =
      typeof data === "object" &&
      data !== null &&
      "error" in data &&
      typeof (data as { error: unknown }).error === "string"
        ? (data as { error: string }).error
        : `HTTP-fel ${res.status}`;
    throw new ApiError(res.status, msg);
  }
  return data as T;
}

export interface BootstrapInfo {
  setup_required: boolean;
  discord_configured: boolean;
  admin_logged_in: boolean;
  user_logged_in: boolean;
  public_url: string;
  rp_id: string;
  max_guests: number;
}

export interface UserProfile {
  discord_id: string;
  discord_username: string;
  discord_global_name: string;
  discord_avatar: string;
  mc_uuid: string;
  mc_username: string;
  mc_username_updated_at: string | null;
  mc_last_seen_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface Guest {
  id: string;
  sponsor_discord_id: string;
  sponsor_name?: string;
  sponsor_username?: string;
  mc_uuid: string;
  mc_username: string;
  mc_username_updated_at: string;
  mc_last_seen_at: string | null;
  programme: string;
  is_alumni: boolean;
  pledge_accepted_at: string;
  pledge_version: string;
  created_at: string;
}

export interface MeResponse {
  user: UserProfile;
  guests: Guest[];
  max_guests: number;
  discord_invite_url: string;
}

export interface UploadItem {
  id: string;
  filename: string;
  original_name: string;
  content_type: string;
  size_bytes: number;
  url: string;
  created_at: string;
}

export interface AdminContentResponse {
  markdown: string;
  html: string;
  uploads: UploadItem[];
}

export interface DiscordGuild {
  guild_id: string;
  name: string;
  added_at: string;
}

export interface NtfyConfig {
  enabled: boolean;
  server_url: string;
  topic: string;
  token_set: boolean;
  priority: string;
}

export interface AdminSettingsResponse {
  discord: {
    client_id: string;
    client_secret_set: boolean;
    bot_token_set: boolean;
  };
  discord_invite_url: string;
  guilds: DiscordGuild[];
  ntfy: NtfyConfig;
  discord_redirect_uri: string;
  ws_public_url: string;
  public_url: string;
  max_guests_per_user: number;
  kick_message: string;
}

export interface MCServerLive {
  server_id: string;
  connected: boolean;
  remote_addr?: string;
  loader?: string;
  minecraft_version?: string;
  mod_version?: string;
  online_players: number;
  connected_at?: string;
  last_heartbeat_at?: string;
}

export interface MCServerView {
  id: string;
  name: string;
  description: string;
  token_prefix: string;
  created_at: string;
  rotated_at: string;
  last_connected_at: string | null;
  live: MCServerLive | null;
}

export interface AdminPasskey {
  id: string;
  label: string;
  created_at: string;
  last_used_at: string | null;
}

export interface AuditEntry {
  id: number;
  actor_type: string;
  actor_id: string;
  actor_name: string;
  action: string;
  target_uuid: string;
  target_name: string;
  details: string;
  created_at: string;
}

export interface AdminOverview {
  version: string;
  total_users: number;
  total_guests: number;
  total_whitelisted: number;
  total_servers: number;
  connected_servers: number;
  online_players: number;
  total_guilds: number;
  journal_mode: string;
}
