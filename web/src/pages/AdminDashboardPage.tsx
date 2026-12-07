import React, { useCallback, useEffect, useState } from "react";
import {
  Activity,
  Bell,
  BookOpen,
  CheckCircle2,
  Code2,
  Copy,
  Eye,
  FileText,
  ImagePlus,
  KeyRound,
  Loader2,
  LogOut,
  Plus,
  RefreshCw,
  RotateCw,
  ScrollText,
  Search,
  Send,
  Server,
  Settings2,
  Shield,
  Trash2,
  Users,
  Wifi,
  WifiOff,
  XCircle,
} from "lucide-react";
import { toast } from "sonner";
import {
  apiFetch,
  type AdminContentResponse,
  type AdminOverview,
  type AdminPasskey,
  type AdminSettingsResponse,
  type AuditEntry,
  type Guest,
  type MCServerView,
  type UploadItem,
  type UserProfile,
} from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { updateCachedHomeHtml } from "@/lib/initialData";
import { performWebAuthnRegistration } from "@/lib/webauthn";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Separator } from "@/components/ui/separator";
import { Switch } from "@/components/ui/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

interface AdminDashboardPageProps {
  onLogout: () => void;
}

function copyText(text: string, label = "Kopierad till urklipp") {
  navigator.clipboard.writeText(text).then(
    () => toast.success(label),
    () => toast.error("Kunde inte kopiera till urklipp")
  );
}

const VALID_ADMIN_TABS = new Set([
  "players",
  "content",
  "discord",
  "servers",
  "ntfy",
  "passkeys",
  "audit",
]);

function readTabFromUrl(): string {
  const t = new URLSearchParams(window.location.search).get("tab");
  return t && VALID_ADMIN_TABS.has(t) ? t : "players";
}

export function AdminDashboardPage({ onLogout }: AdminDashboardPageProps) {
  const [activeTab, setActiveTab] = useState<string>(readTabFromUrl);
  const [overview, setOverview] = useState<AdminOverview | null>(null);
  const [settings, setSettings] = useState<AdminSettingsResponse | null>(null);
  const [servers, setServers] = useState<MCServerView[]>([]);
  const [wsPublicUrl, setWsPublicUrl] = useState("");
  const [passkeys, setPasskeys] = useState<AdminPasskey[]>([]);
  const [users, setUsers] = useState<UserProfile[]>([]);
  const [guests, setGuests] = useState<Guest[]>([]);
  const [audit, setAudit] = useState<AuditEntry[]>([]);
  const [loading, setLoading] = useState(true);

  // Filters & forms
  const [search, setSearch] = useState("");
  const [maxGuestsInput, setMaxGuestsInput] = useState("5");
  const [kickMsgInput, setKickMsgInput] = useState("");
  const [savingGeneral, setSavingGeneral] = useState(false);

  // Discord form & test states
  const [clientId, setClientId] = useState("");
  const [clientSecret, setClientSecret] = useState("");
  const [botToken, setBotToken] = useState("");
  const [discordInviteUrl, setDiscordInviteUrl] = useState("");
  const [savingDiscord, setSavingDiscord] = useState(false);
  const [newGuildId, setNewGuildId] = useState("");
  const [newGuildName, setNewGuildName] = useState("");
  const [addingGuild, setAddingGuild] = useState(false);
  const [botTestResult, setBotTestResult] = useState<{
    ok: boolean;
    username?: string;
    bot_id?: string;
    error?: string;
  } | null>(null);
  const [guildTestResults, setGuildTestResults] = useState<
    { guild_id: string; name: string; ok: boolean; member_count?: number; error?: string }[] | null
  >(null);
  const [testMemberId, setTestMemberId] = useState("");
  const [memberTestResult, setMemberTestResult] = useState<{
    allowed: boolean;
    results: { guild_id: string; name: string; member: boolean; error?: string }[];
  } | null>(null);
  const [testingDiscord, setTestingDiscord] = useState(false);

  // MC server creation & token modal
  const [newServerName, setNewServerName] = useState("");
  const [newServerDesc, setNewServerDesc] = useState("");
  const [creatingServer, setCreatingServer] = useState(false);
  const [tokenModal, setTokenModal] = useState<{
    serverName: string;
    token: string;
    wsUrl: string;
  } | null>(null);

  // Passkey creation
  const [newKeyLabel, setNewKeyLabel] = useState("");
  const [addingKey, setAddingKey] = useState(false);

  // Front page Markdown editor & uploads state
  const [homeMarkdown, setHomeMarkdown] = useState("");
  const [homePreviewHtml, setHomePreviewHtml] = useState("");
  const [contentSubTab, setContentSubTab] = useState<"edit" | "preview">("edit");
  const [loadingPreview, setLoadingPreview] = useState(false);
  const [savingContent, setSavingContent] = useState(false);
  const [uploads, setUploads] = useState<UploadItem[]>([]);
  const [uploadingImage, setUploadingImage] = useState(false);

  // ntfy notifications form & test state
  const [ntfyEnabled, setNtfyEnabled] = useState(false);
  const [ntfyServerUrl, setNtfyServerUrl] = useState("https://ntfy.sh");
  const [ntfyTopic, setNtfyTopic] = useState("");
  const [ntfyToken, setNtfyToken] = useState("");
  const [ntfyPriority, setNtfyPriority] = useState("3");
  const [savingNtfy, setSavingNtfy] = useState(false);
  const [testingNtfy, setTestingNtfy] = useState(false);
  const [ntfyTestResult, setNtfyTestResult] = useState<{
    ok: boolean;
    error?: string;
  } | null>(null);

  const loadAll = useCallback(async () => {
    try {
      const [ov, st, srvs, pks, pls, aud, cnt] = await Promise.all([
        apiFetch<AdminOverview>("/api/admin/overview"),
        apiFetch<AdminSettingsResponse>("/api/admin/settings"),
        apiFetch<{ servers: MCServerView[]; ws_public_url: string }>(
          "/api/admin/servers"
        ),
        apiFetch<{ passkeys: AdminPasskey[] }>("/api/admin/passkeys"),
        apiFetch<{ users: UserProfile[]; guests: Guest[] }>(
          "/api/admin/players"
        ),
        apiFetch<{ entries: AuditEntry[] }>("/api/admin/audit"),
        apiFetch<AdminContentResponse>("/api/admin/content"),
      ]);
      setOverview(ov);
      setSettings(st);
      setClientId(st.discord.client_id || "");
      setDiscordInviteUrl(st.discord_invite_url || "");
      setMaxGuestsInput(String(st.max_guests_per_user));
      setKickMsgInput(st.kick_message || "");
      setHomeMarkdown(cnt.markdown);
      setHomePreviewHtml(cnt.html);
      setUploads(cnt.uploads);
      if (st.ntfy) {
        setNtfyEnabled(st.ntfy.enabled);
        setNtfyServerUrl(st.ntfy.server_url || "https://ntfy.sh");
        setNtfyTopic(st.ntfy.topic || "");
        setNtfyPriority(st.ntfy.priority || "3");
      }
      setServers(srvs.servers);
      setWsPublicUrl(srvs.ws_public_url);
      setPasskeys(pks.passkeys);
      setUsers(pls.users);
      setGuests(pls.guests);
      setAudit(aud.entries);
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : "Kunde inte ladda admin-data"
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  useEffect(() => {
    const onPop = () => setActiveTab(readTabFromUrl());
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);

  const handleTabChange = (nextTab: string) => {
    if (!VALID_ADMIN_TABS.has(nextTab)) return;
    setActiveTab(nextTab);
    const url = new URL(window.location.href);
    url.searchParams.set("tab", nextTab);
    window.history.replaceState({}, "", url.pathname + url.search);
  };

  const handleLogout = async () => {
    await apiFetch("/api/admin/auth/logout", { method: "POST" });
    onLogout();
    toast.success("Utloggad från adminpanelen");
  };

  // General settings
  const handleSaveGeneral = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingGeneral(true);
    try {
      await apiFetch("/api/admin/settings/general", {
        method: "PUT",
        body: JSON.stringify({
          max_guests_per_user: Number(maxGuestsInput) || 0,
          kick_message: kickMsgInput,
        }),
      });
      toast.success("Allmänna inställningar sparade och synkade");
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte spara");
    } finally {
      setSavingGeneral(false);
    }
  };

  // Discord handlers
  const handleSaveDiscord = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingDiscord(true);
    try {
      await apiFetch("/api/admin/settings/discord", {
        method: "PUT",
        body: JSON.stringify({
          client_id: clientId.trim(),
          client_secret: clientSecret.trim() ? clientSecret.trim() : null,
          bot_token: botToken.trim() ? botToken.trim() : null,
          invite_url: discordInviteUrl.trim(),
        }),
      });
      setClientSecret("");
      setBotToken("");
      toast.success("Discord-inställningar sparade");
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte spara");
    } finally {
      setSavingDiscord(false);
    }
  };

  const handleAddGuild = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newGuildId.trim()) return;
    setAddingGuild(true);
    try {
      await apiFetch("/api/admin/discord/guilds", {
        method: "POST",
        body: JSON.stringify({
          guild_id: newGuildId.trim(),
          name: newGuildName.trim(),
        }),
      });
      setNewGuildId("");
      setNewGuildName("");
      toast.success("Discord-server tillagd");
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte lägga till");
    } finally {
      setAddingGuild(false);
    }
  };

  const handleDeleteGuild = async (gid: string) => {
    try {
      await apiFetch(`/api/admin/discord/guilds/${encodeURIComponent(gid)}`, {
        method: "DELETE",
      });
      toast.success("Discord-server borttagen");
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte ta bort");
    }
  };

  const handleTestBot = async () => {
    setTestingDiscord(true);
    setBotTestResult(null);
    try {
      const res = await apiFetch<{
        ok: boolean;
        username?: string;
        bot_id?: string;
        error?: string;
      }>("/api/admin/discord/test-bot", { method: "POST" });
      setBotTestResult(res);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Test misslyckades");
    } finally {
      setTestingDiscord(false);
    }
  };

  const handleTestGuilds = async () => {
    setTestingDiscord(true);
    setGuildTestResults(null);
    try {
      const res = await apiFetch<{
        results: {
          guild_id: string;
          name: string;
          ok: boolean;
          member_count?: number;
          error?: string;
        }[];
      }>("/api/admin/discord/test-guilds", { method: "POST" });
      setGuildTestResults(res.results);
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Test misslyckades");
    } finally {
      setTestingDiscord(false);
    }
  };

  const handleTestMember = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!testMemberId.trim()) return;
    setTestingDiscord(true);
    setMemberTestResult(null);
    try {
      const res = await apiFetch<{
        allowed: boolean;
        results: {
          guild_id: string;
          name: string;
          member: boolean;
          error?: string;
        }[];
      }>("/api/admin/discord/test-member", {
        method: "POST",
        body: JSON.stringify({ discord_user_id: testMemberId.trim() }),
      });
      setMemberTestResult(res);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Test misslyckades");
    } finally {
      setTestingDiscord(false);
    }
  };

  // MC Server handlers
  const handleCreateServer = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newServerName.trim()) return;
    setCreatingServer(true);
    try {
      const res = await apiFetch<{
        server: MCServerView;
        token: string;
        ws_public_url: string;
      }>("/api/admin/servers", {
        method: "POST",
        body: JSON.stringify({
          name: newServerName.trim(),
          description: newServerDesc.trim(),
        }),
      });
      setNewServerName("");
      setNewServerDesc("");
      setTokenModal({
        serverName: res.server.name,
        token: res.token,
        wsUrl: res.ws_public_url,
      });
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte skapa server");
    } finally {
      setCreatingServer(false);
    }
  };

  const handleRotateServer = async (srv: MCServerView) => {
    try {
      const res = await apiFetch<{
        server: MCServerView;
        token: string;
        ws_public_url: string;
      }>(`/api/admin/servers/${encodeURIComponent(srv.id)}/rotate`, {
        method: "POST",
      });
      setTokenModal({
        serverName: res.server.name,
        token: res.token,
        wsUrl: res.ws_public_url,
      });
      toast.success("Ny token genererad — gamla anslutningen kopplades ned");
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte rotera token");
    }
  };

  const handleDeleteServer = async (srv: MCServerView) => {
    try {
      await apiFetch(`/api/admin/servers/${encodeURIComponent(srv.id)}`, {
        method: "DELETE",
      });
      toast.success(`Servern ${srv.name} togs bort`);
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte ta bort");
    }
  };

  const handlePingServer = async (srv: MCServerView) => {
    try {
      const res = await apiFetch<{ latency_ms: number }>(
        `/api/admin/servers/${encodeURIComponent(srv.id)}/ping`,
        { method: "POST" }
      );
      toast.success(`${srv.name} svarade på ${res.latency_ms} ms`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Ping misslyckades");
    }
  };

  const handleSyncServer = async (srv: MCServerView) => {
    try {
      await apiFetch(`/api/admin/servers/${encodeURIComponent(srv.id)}/sync`, {
        method: "POST",
      });
      toast.success(`Full vitlistesynk skickad till ${srv.name}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Synk misslyckades");
    }
  };

  // Front page content & image upload handlers
  const handleContentTabSwitch = async (next: string) => {
    const mode = next === "preview" ? "preview" : "edit";
    setContentSubTab(mode);
    if (mode === "preview") {
      setLoadingPreview(true);
      try {
        const res = await apiFetch<{ html: string }>(
          "/api/admin/content/preview",
          {
            method: "POST",
            body: JSON.stringify({ markdown: homeMarkdown }),
          }
        );
        setHomePreviewHtml(res.html);
      } catch (err) {
        toast.error(
          err instanceof Error ? err.message : "Kunde inte förhandsgranska"
        );
      } finally {
        setLoadingPreview(false);
      }
    }
  };

  const handleSaveContent = async () => {
    setSavingContent(true);
    try {
      const res = await apiFetch<{ html: string }>("/api/admin/content", {
        method: "PUT",
        body: JSON.stringify({ markdown: homeMarkdown }),
      });
      setHomePreviewHtml(res.html);
      updateCachedHomeHtml(res.html);
      toast.success("Startsidan har sparats!");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte spara");
    } finally {
      setSavingContent(false);
    }
  };

  const handleUploadImage = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    setUploadingImage(true);
    try {
      const fd = new FormData();
      fd.append("file", file);
      const res = await fetch("/api/admin/uploads", {
        method: "POST",
        body: fd,
        credentials: "same-origin",
      });
      const data = await res.json();
      if (!res.ok) {
        throw new Error(data?.error || `HTTP-fel ${res.status}`);
      }
      setUploads((prev) => [data.upload as UploadItem, ...prev]);
      toast.success(`Bilden "${file.name}" laddades upp!`);
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : "Uppladdningen misslyckades"
      );
    } finally {
      setUploadingImage(false);
    }
  };

  const handleDeleteUpload = async (u: UploadItem) => {
    try {
      await apiFetch(`/api/admin/uploads/${encodeURIComponent(u.id)}`, {
        method: "DELETE",
      });
      setUploads((prev) => prev.filter((item) => item.id !== u.id));
      toast.success(`Bilden "${u.original_name}" togs bort`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte ta bort");
    }
  };

  const insertImageIntoMarkdown = (u: UploadItem) => {
    const alt = u.original_name.replace(/\.[^.]+$/, "");
    const snippet = `\n![${alt}](${u.url})\n`;
    setHomeMarkdown((prev) => prev + snippet);
    setContentSubTab("edit");
    toast.success("Bild-Markdown infogad i editorn");
  };

  // ntfy handlers
  const handleSaveNtfy = async (e: React.FormEvent, clearToken = false) => {
    e.preventDefault();
    setSavingNtfy(true);
    setNtfyTestResult(null);
    try {
      await apiFetch("/api/admin/settings/ntfy", {
        method: "PUT",
        body: JSON.stringify({
          enabled: ntfyEnabled,
          server_url: ntfyServerUrl.trim() || "https://ntfy.sh",
          topic: ntfyTopic.trim(),
          token: ntfyToken.trim() ? ntfyToken.trim() : null,
          clear_token: clearToken,
          priority: ntfyPriority,
        }),
      });
      setNtfyToken("");
      toast.success(
        clearToken
          ? "ntfy-token borttagen"
          : "ntfy-inställningar sparade"
      );
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte spara");
    } finally {
      setSavingNtfy(false);
    }
  };

  const handleTestNtfy = async () => {
    setTestingNtfy(true);
    setNtfyTestResult(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(
        "/api/admin/ntfy/test",
        { method: "POST" }
      );
      setNtfyTestResult(res);
      if (res.ok) {
        toast.success("Testnotis skickad till ntfy!");
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Testnotis misslyckades");
    } finally {
      setTestingNtfy(false);
    }
  };

  // Passkey handlers
  const handleAddPasskey = async (e: React.FormEvent) => {
    e.preventDefault();
    setAddingKey(true);
    try {
      const begin = await apiFetch<{ challenge_id: string; options: unknown }>(
        "/api/admin/passkeys/begin",
        {
          method: "POST",
          body: JSON.stringify({
            label: newKeyLabel.trim() || "Extra säkerhetsnyckel",
          }),
        }
      );
      const attestation = await performWebAuthnRegistration(begin.options);
      await apiFetch("/api/admin/passkeys/finish", {
        method: "POST",
        headers: { "X-WebAuthn-Challenge": begin.challenge_id },
        body: JSON.stringify(attestation),
      });
      setNewKeyLabel("");
      toast.success("Ny säkerhetsnyckel registrerad");
      void loadAll();
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : "Kunde inte registrera nyckel"
      );
    } finally {
      setAddingKey(false);
    }
  };

  const handleDeletePasskey = async (pk: AdminPasskey) => {
    try {
      await apiFetch(`/api/admin/passkeys/${encodeURIComponent(pk.id)}`, {
        method: "DELETE",
      });
      toast.success(`Säkerhetsnyckeln "${pk.label}" togs bort`);
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte ta bort");
    }
  };

  // Player admin actions
  const handleClearUserMc = async (u: UserProfile) => {
    try {
      await apiFetch(
        `/api/admin/users/${encodeURIComponent(u.discord_id)}/minecraft`,
        { method: "DELETE" }
      );
      toast.success(`Vitlistning för ${u.mc_username} borttagen`);
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte ta bort");
    }
  };

  const handleDeleteGuestAdmin = async (g: Guest) => {
    try {
      await apiFetch(`/api/admin/guests/${encodeURIComponent(g.id)}`, {
        method: "DELETE",
      });
      toast.success(`Gästen ${g.mc_username} borttagen`);
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Kunde inte ta bort");
    }
  };

  const handleRefreshMojang = async (uuid: string) => {
    try {
      const res = await apiFetch<{ username: string }>(
        `/api/admin/players/${encodeURIComponent(uuid)}/refresh`,
        { method: "POST" }
      );
      toast.success(`Mojang-namn uppdaterat: ${res.username}`);
      void loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Mojang-uppslag misslyckades");
    }
  };

  if (loading) {
    return (
      <div className="flex items-center justify-center py-20 text-muted-foreground">
        <Loader2 className="mr-2 size-5 animate-spin" />
        Laddar administratörspanel...
      </div>
    );
  }

  const q = search.trim().toLowerCase();
  const filteredUsers = users.filter(
    (u) =>
      !q ||
      u.discord_username.toLowerCase().includes(q) ||
      u.discord_global_name.toLowerCase().includes(q) ||
      u.mc_username.toLowerCase().includes(q) ||
      u.mc_uuid.toLowerCase().includes(q)
  );
  const filteredGuests = guests.filter(
    (g) =>
      !q ||
      g.mc_username.toLowerCase().includes(q) ||
      g.mc_uuid.toLowerCase().includes(q) ||
      g.programme.toLowerCase().includes(q) ||
      (g.sponsor_username || "").toLowerCase().includes(q) ||
      (g.sponsor_name || "").toLowerCase().includes(q)
  );

  const tomlSnippet = tokenModal
    ? `# Lägg denna fil i Minecraft-serverns config/itmc.toml\nserver_url = "${tokenModal.wsUrl}"\napi_token = "${tokenModal.token}"\nreconnect_initial_seconds = 3\nreconnect_max_seconds = 60\n`
    : "";

  return (
    <div className="space-y-6">
      <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
        <div>
          <h1 className="flex flex-wrap items-center gap-2 text-2xl font-semibold tracking-tight">
            <Shield className="size-6 text-primary" />
            Administratörspanel
            {overview?.version && (
              <Badge variant="outline" className="font-mono text-xs font-normal">
                v{overview.version}
              </Badge>
            )}
          </h1>
          <p className="text-sm text-muted-foreground">
            Hantera vitlista, Discord-koppling, Minecraft-servrar och
            säkerhetsnycklar.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => void loadAll()}>
            <RefreshCw className="mr-2 size-4" />
            Uppdatera
          </Button>
          <Button variant="outline" size="sm" onClick={handleLogout}>
            <LogOut className="mr-2 size-4" />
            Logga ut
          </Button>
        </div>
      </div>

      {/* Overview Stats */}
      {overview && (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>Vitlistade spelare</CardDescription>
              <CardTitle className="text-3xl">
                {overview.total_whitelisted}
              </CardTitle>
            </CardHeader>
            <CardContent className="text-xs text-muted-foreground">
              {overview.total_users} IT-konton · {overview.total_guests} gäster
            </CardContent>
          </Card>
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>Anslutna MC-servrar</CardDescription>
              <CardTitle className="text-3xl">
                {overview.connected_servers} / {overview.total_servers}
              </CardTitle>
            </CardHeader>
            <CardContent className="text-xs text-muted-foreground">
              {overview.online_players} spelare online just nu
            </CardContent>
          </Card>
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>Godkända Discord-servrar</CardDescription>
              <CardTitle className="text-3xl">{overview.total_guilds}</CardTitle>
            </CardHeader>
            <CardContent className="text-xs text-muted-foreground">
              Medlemskap i minst en krävs
            </CardContent>
          </Card>
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>Databas</CardDescription>
              <CardTitle className="text-3xl uppercase">
                {overview.journal_mode}
              </CardTitle>
            </CardHeader>
            <CardContent className="text-xs text-muted-foreground">
              SQLite (C / WAL-läge)
            </CardContent>
          </Card>
        </div>
      )}

      <Tabs value={activeTab} onValueChange={handleTabChange} className="space-y-4">
        <TabsList className="flex w-full flex-wrap justify-start gap-1 p-1 group-data-horizontal/tabs:h-auto sm:w-fit [&>[data-slot=tabs-trigger]]:h-8 [&>[data-slot=tabs-trigger]]:flex-none [&>[data-slot=tabs-trigger]]:px-2.5">
          <TabsTrigger value="players" className="gap-1.5">
            <Users className="size-4" />
            Spelare & Inställningar
          </TabsTrigger>
          <TabsTrigger value="content" className="gap-1.5">
            <FileText className="size-4" />
            Startsida
          </TabsTrigger>
          <TabsTrigger value="discord" className="gap-1.5">
            <BookOpen className="size-4" />
            Discord
          </TabsTrigger>
          <TabsTrigger value="servers" className="gap-1.5">
            <Server className="size-4" />
            MC-servrar
          </TabsTrigger>
          <TabsTrigger value="ntfy" className="gap-1.5">
            <Bell className="size-4" />
            Notiser (ntfy)
          </TabsTrigger>
          <TabsTrigger value="passkeys" className="gap-1.5">
            <KeyRound className="size-4" />
            Säkerhetsnycklar
          </TabsTrigger>
          <TabsTrigger value="audit" className="gap-1.5">
            <ScrollText className="size-4" />
            Händelselogg
          </TabsTrigger>
        </TabsList>

        {/* PLAYERS & GENERAL SETTINGS TAB */}
        <TabsContent value="players" className="space-y-6">
          <div className="relative max-w-sm">
            <Search className="pointer-events-none absolute top-2.5 left-3 size-4 text-muted-foreground" />
            <Input
              placeholder="Sök spelare, UUID, Discord, program..."
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="pl-9"
            />
          </div>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">
                IT-medlemmar ({filteredUsers.length})
              </CardTitle>
            </CardHeader>
            <CardContent className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Discord</TableHead>
                    <TableHead>Minecraft</TableHead>
                    <TableHead>Senast sedd</TableHead>
                    <TableHead className="text-right">Åtgärder</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {filteredUsers.length === 0 ? (
                    <TableRow>
                      <TableCell
                        colSpan={4}
                        className="text-center text-muted-foreground"
                      >
                        Inga användare hittades.
                      </TableCell>
                    </TableRow>
                  ) : (
                    filteredUsers.map((u) => (
                      <TableRow key={u.discord_id}>
                        <TableCell>
                          <div className="font-medium">
                            {u.discord_global_name || u.discord_username}
                          </div>
                          <div className="font-mono text-xs text-muted-foreground">
                            @{u.discord_username} ({u.discord_id})
                          </div>
                        </TableCell>
                        <TableCell>
                          {u.mc_uuid ? (
                            <div>
                              <div className="font-medium">{u.mc_username}</div>
                              <div className="font-mono text-xs text-muted-foreground">
                                {u.mc_uuid}
                              </div>
                            </div>
                          ) : (
                            <span className="text-xs text-muted-foreground">
                              Ej registrerad
                            </span>
                          )}
                        </TableCell>
                        <TableCell className="font-mono text-xs">
                          {formatDateTime(u.mc_last_seen_at)}
                        </TableCell>
                        <TableCell className="text-right">
                          {u.mc_uuid && (
                            <div className="inline-flex gap-1">
                              <Button
                                size="sm"
                                variant="ghost"
                                title="Uppdatera från Mojang"
                                onClick={() => handleRefreshMojang(u.mc_uuid)}
                              >
                                <RefreshCw className="size-4" />
                              </Button>
                              <Button
                                size="sm"
                                variant="ghost"
                                className="text-destructive hover:text-destructive"
                                title="Ta bort vitlistning"
                                onClick={() => handleClearUserMc(u)}
                              >
                                <Trash2 className="size-4" />
                              </Button>
                            </div>
                          )}
                        </TableCell>
                      </TableRow>
                    ))
                  )}
                </TableBody>
              </Table>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">
                Gäster ({filteredGuests.length})
              </CardTitle>
            </CardHeader>
            <CardContent className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Minecraft</TableHead>
                    <TableHead>Program & Status</TableHead>
                    <TableHead>Värd (IT)</TableHead>
                    <TableHead>Försäkran godkänd</TableHead>
                    <TableHead className="text-right">Åtgärder</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {filteredGuests.length === 0 ? (
                    <TableRow>
                      <TableCell
                        colSpan={5}
                        className="text-center text-muted-foreground"
                      >
                        Inga gäster hittades.
                      </TableCell>
                    </TableRow>
                  ) : (
                    filteredGuests.map((g) => (
                      <TableRow key={g.id}>
                        <TableCell>
                          <div className="font-medium">{g.mc_username}</div>
                          <div className="font-mono text-xs text-muted-foreground">
                            {g.mc_uuid}
                          </div>
                        </TableCell>
                        <TableCell>
                          <div className="text-sm">{g.programme}</div>
                          <Badge
                            variant={g.is_alumni ? "secondary" : "outline"}
                            className="mt-1"
                          >
                            {g.is_alumni ? "Alumn" : "Nuvarande"}
                          </Badge>
                        </TableCell>
                        <TableCell>
                          <div className="text-sm">
                            {g.sponsor_name || g.sponsor_username}
                          </div>
                          <div className="font-mono text-xs text-muted-foreground">
                            @{g.sponsor_username}
                          </div>
                        </TableCell>
                        <TableCell className="font-mono text-xs">
                          {formatDateTime(g.pledge_accepted_at)}
                        </TableCell>
                        <TableCell className="text-right">
                          <div className="inline-flex gap-1">
                            <Button
                              size="sm"
                              variant="ghost"
                              title="Uppdatera från Mojang"
                              onClick={() => handleRefreshMojang(g.mc_uuid)}
                            >
                              <RefreshCw className="size-4" />
                            </Button>
                            <Button
                              size="sm"
                              variant="ghost"
                              className="text-destructive hover:text-destructive"
                              title="Ta bort gäst"
                              onClick={() => handleDeleteGuestAdmin(g)}
                            >
                              <Trash2 className="size-4" />
                            </Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    ))
                  )}
                </TableBody>
              </Table>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2 text-base">
                <Settings2 className="size-4 text-primary" />
                Allmänna inställningar
              </CardTitle>
            </CardHeader>
            <CardContent>
              <form onSubmit={handleSaveGeneral} className="space-y-4 max-w-lg">
                <div className="space-y-2">
                  <Label htmlFor="max-guests">
                    Max antal gäster per IT-medlem
                  </Label>
                  <Input
                    id="max-guests"
                    type="number"
                    min={0}
                    max={100}
                    value={maxGuestsInput}
                    onChange={(e) => setMaxGuestsInput(e.target.value)}
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="kick-msg">
                    Meddelande vid nekad anslutning (ej vitlistad)
                  </Label>
                  <Input
                    id="kick-msg"
                    value={kickMsgInput}
                    onChange={(e) => setKickMsgInput(e.target.value)}
                  />
                </div>
                <Button type="submit" disabled={savingGeneral}>
                  {savingGeneral && (
                    <Loader2 className="mr-2 size-4 animate-spin" />
                  )}
                  Spara inställningar
                </Button>
              </form>
            </CardContent>
          </Card>
        </TabsContent>

        {/* FRONT PAGE CONTENT & UPLOADS TAB */}
        <TabsContent value="content" className="space-y-6">
          <Card>
            <CardHeader>
              <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
                <div>
                  <CardTitle className="flex items-center gap-2 text-base">
                    <FileText className="size-4 text-primary" />
                    Startsida (Markdown)
                  </CardTitle>
                  <CardDescription>
                    Renderas till säker HTML i Go-backend och visas på{" "}
                    <code className="font-mono">/</code>. Stöder GFM (tabeller,
                    kodblock, listor, bilder).
                  </CardDescription>
                </div>
                <Button
                  type="button"
                  onClick={() => void handleSaveContent()}
                  disabled={savingContent}
                >
                  {savingContent && (
                    <Loader2 className="mr-2 size-4 animate-spin" />
                  )}
                  Spara startsida
                </Button>
              </div>
            </CardHeader>
            <CardContent className="space-y-4">
              <Tabs
                value={contentSubTab}
                onValueChange={(v) => void handleContentTabSwitch(v)}
              >
                <TabsList>
                  <TabsTrigger value="edit" className="gap-1.5">
                    <Code2 className="size-4" />
                    Redigera (kod)
                  </TabsTrigger>
                  <TabsTrigger value="preview" className="gap-1.5">
                    <Eye className="size-4" />
                    Förhandsgranska
                  </TabsTrigger>
                </TabsList>

                <TabsContent value="edit" className="mt-3">
                  <textarea
                    value={homeMarkdown}
                    onChange={(e) => setHomeMarkdown(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Tab") {
                        e.preventDefault();
                        const el = e.currentTarget;
                        const start = el.selectionStart;
                        const end = el.selectionEnd;
                        const next =
                          homeMarkdown.slice(0, start) +
                          "  " +
                          homeMarkdown.slice(end);
                        setHomeMarkdown(next);
                        requestAnimationFrame(() => {
                          el.selectionStart = el.selectionEnd = start + 2;
                        });
                      }
                    }}
                    rows={18}
                    spellCheck={false}
                    placeholder="# Välkommen till ITMC..."
                    className="w-full rounded-lg border border-input bg-muted/30 p-3.5 font-mono text-xs leading-relaxed text-foreground shadow-xs focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                  />
                </TabsContent>

                <TabsContent value="preview" className="mt-3">
                  <div className="min-h-[340px] rounded-lg border bg-background p-6">
                    {loadingPreview ? (
                      <div className="flex items-center justify-center py-16 text-sm text-muted-foreground">
                        <Loader2 className="mr-2 size-4 animate-spin" />
                        Renderar förhandsgranskning...
                      </div>
                    ) : (
                      <article
                        className="itmc-markdown mx-auto max-w-3xl"
                        dangerouslySetInnerHTML={{ __html: homePreviewHtml }}
                      />
                    )}
                  </div>
                </TabsContent>
              </Tabs>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
                <div>
                  <CardTitle className="flex items-center gap-2 text-base">
                    <ImagePlus className="size-4 text-primary" />
                    Uppladdade bilder ({uploads.length})
                  </CardTitle>
                  <CardDescription>
                    Sparas i datakatalogen (<code className="font-mono">/uploads/...</code>
                    ). Stöder JXL, AVIF, SVG, JPEG, PNG, GIF och WebP (max 15 MB).
                  </CardDescription>
                </div>
                <label className="inline-flex cursor-pointer items-center justify-center gap-2 rounded-md bg-primary px-3.5 py-2 text-sm font-medium text-primary-foreground shadow-xs transition-opacity hover:opacity-90">
                  {uploadingImage ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : (
                    <ImagePlus className="size-4" />
                  )}
                  Ladda upp bild
                  <input
                    type="file"
                    accept=".jxl,.avif,.svg,.jpg,.jpeg,.png,.gif,.webp,image/*"
                    className="hidden"
                    disabled={uploadingImage}
                    onChange={(e) => void handleUploadImage(e)}
                  />
                </label>
              </div>
            </CardHeader>
            <CardContent>
              {uploads.length === 0 ? (
                <div className="rounded-lg border border-dashed py-10 text-center text-sm text-muted-foreground">
                  Inga bilder uppladdade ännu.
                </div>
              ) : (
                <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                  {uploads.map((u) => {
                    const mdSnippet = `![${u.original_name.replace(/\.[^.]+$/, "")}](${u.url})`;
                    const kb = (u.size_bytes / 1024).toFixed(1);
                    return (
                      <div
                        key={u.id}
                        className="flex flex-col overflow-hidden rounded-lg border bg-card"
                      >
                        <div className="flex h-36 items-center justify-center overflow-hidden bg-muted/40 p-2">
                          <img
                            src={u.url}
                            alt={u.original_name}
                            loading="lazy"
                            className="max-h-full max-w-full rounded object-contain"
                          />
                        </div>
                        <div className="flex flex-1 flex-col justify-between gap-3 p-3">
                          <div className="space-y-0.5">
                            <div
                              className="truncate text-sm font-medium"
                              title={u.original_name}
                            >
                              {u.original_name}
                            </div>
                            <div className="font-mono text-xs text-muted-foreground">
                              {kb} KB · {formatDateTime(u.created_at)}
                            </div>
                          </div>
                          <div className="flex flex-wrap gap-1.5">
                            <Button
                              type="button"
                              size="sm"
                              variant="outline"
                              className="h-7 px-2 text-xs"
                              onClick={() => insertImageIntoMarkdown(u)}
                            >
                              Infoga
                            </Button>
                            <Button
                              type="button"
                              size="sm"
                              variant="outline"
                              className="h-7 px-2 text-xs"
                              onClick={() =>
                                copyText(mdSnippet, "Markdown-bild kopierad")
                              }
                            >
                              <Copy className="mr-1 size-3" />
                              Kopiera MD
                            </Button>
                            <Button
                              type="button"
                              size="sm"
                              variant="ghost"
                              className="ml-auto h-7 px-2 text-destructive hover:text-destructive"
                              onClick={() => void handleDeleteUpload(u)}
                            >
                              <Trash2 className="size-3.5" />
                            </Button>
                          </div>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        {/* DISCORD TAB */}
        <TabsContent value="discord" className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">
                Guide: Skapa och koppla Discord-applikation & bot
              </CardTitle>
              <CardDescription>
                Genom att använda en bot behöver vi bara OAuth2-scopet{" "}
                <code className="font-mono">identify</code> — användare behöver
                inte dela listan över alla sina övriga Discord-servrar.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-3 text-sm">
              <ol className="list-decimal space-y-2.5 pl-5 text-muted-foreground">
                <li>
                  Öppna{" "}
                  <a
                    href="https://discord.com/developers/applications"
                    target="_blank"
                    rel="noreferrer"
                    className="font-medium text-primary underline underline-offset-4"
                  >
                    Discord Developer Portal
                  </a>{" "}
                  och klicka på <strong>New Application</strong> (t.ex.{" "}
                  <code className="font-mono">ITMC</code>).
                </li>
                <li>
                  Gå till <strong>OAuth2</strong> i vänstermenyn:
                  <ul className="mt-1 list-disc space-y-1 pl-5">
                    <li>
                      Kopiera <strong>Client ID</strong> och{" "}
                      <strong>Client Secret</strong> och klistra in nedan.
                    </li>
                    <li>
                      Lägg till följande <strong>Redirect URI</strong>:
                      <div className="mt-1.5 flex items-center gap-2">
                        <code className="rounded border bg-muted px-2 py-1 font-mono text-xs text-foreground">
                          {settings?.discord_redirect_uri}
                        </code>
                        <Button
                          type="button"
                          size="sm"
                          variant="outline"
                          onClick={() =>
                            copyText(
                              settings?.discord_redirect_uri || "",
                              "Redirect URI kopierad"
                            )
                          }
                        >
                          <Copy className="size-3.5" />
                        </Button>
                      </div>
                    </li>
                  </ul>
                </li>
                <li>
                  Gå till <strong>Bot</strong> i vänstermenyn, klicka{" "}
                  <strong>Reset Token</strong> / kopiera din{" "}
                  <strong>Bot Token</strong> och klistra in nedan.
                </li>
                <li>
                  Gå till <strong>OAuth2 → URL Generator</strong>, kryssa i
                  enbart <code className="font-mono">bot</code> (inga extra
                  behörigheter behövs, <code className="font-mono">permissions=0</code>
                  ), öppna länken och bjud in boten till din/dina IT
                  Discord-servrar.
                </li>
                <li>
                  Aktivera <em>Utvecklarläge (Developer Mode)</em> i Discord
                  (Inställningar → Avancerat), högerklicka på respektive
                  Discord-server → <strong>Kopiera server-ID</strong> och lägg
                  till ID:t i listan nedan.
                </li>
              </ol>
            </CardContent>
          </Card>

          <div className="grid gap-6 lg:grid-cols-2">
            <Card>
              <CardHeader>
                <CardTitle className="text-base">
                  OAuth2 & Bot-uppgifter
                </CardTitle>
              </CardHeader>
              <CardContent>
                <form onSubmit={handleSaveDiscord} className="space-y-4">
                  <div className="space-y-2">
                    <Label htmlFor="dc-client-id">Client ID</Label>
                    <Input
                      id="dc-client-id"
                      value={clientId}
                      onChange={(e) => setClientId(e.target.value)}
                      placeholder="123456789012345678"
                    />
                  </div>
                  <div className="space-y-2">
                    <div className="flex items-center justify-between">
                      <Label htmlFor="dc-client-secret">Client Secret</Label>
                      {settings?.discord.client_secret_set && (
                        <Badge variant="secondary">Sparad</Badge>
                      )}
                    </div>
                    <Input
                      id="dc-client-secret"
                      type="password"
                      value={clientSecret}
                      onChange={(e) => setClientSecret(e.target.value)}
                      placeholder={
                        settings?.discord.client_secret_set
                          ? "Lämna tomt för att behålla nuvarande"
                          : "Klistra in Client Secret"
                      }
                    />
                  </div>
                  <div className="space-y-2">
                    <div className="flex items-center justify-between">
                      <Label htmlFor="dc-bot-token">Bot Token</Label>
                      {settings?.discord.bot_token_set && (
                        <Badge variant="secondary">Sparad</Badge>
                      )}
                    </div>
                    <Input
                      id="dc-bot-token"
                      type="password"
                      value={botToken}
                      onChange={(e) => setBotToken(e.target.value)}
                      placeholder={
                        settings?.discord.bot_token_set
                          ? "Lämna tomt för att behålla nuvarande"
                          : "Klistra in Bot Token"
                      }
                    />
                  </div>
                  <Separator />
                  <div className="space-y-2">
                    <Label htmlFor="dc-invite-url">
                      Permanent inbjudningslänk till ITMC Discord-server (valfritt)
                    </Label>
                    <Input
                      id="dc-invite-url"
                      type="url"
                      value={discordInviteUrl}
                      onChange={(e) => setDiscordInviteUrl(e.target.value)}
                      placeholder="https://discord.gg/..."
                    />
                    <p className="text-xs text-muted-foreground">
                      Visas enbart för inloggade IT-medlemmar på{" "}
                      <code className="font-mono">/konto</code> så de kan dela
                      länken med vänner de bjudit in.
                    </p>
                  </div>
                  <Button type="submit" disabled={savingDiscord}>
                    {savingDiscord && (
                      <Loader2 className="mr-2 size-4 animate-spin" />
                    )}
                    Spara Discord-uppgifter
                  </Button>
                </form>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle className="text-base">
                  Godkända Discord-servrar (Guilds)
                </CardTitle>
                <CardDescription>
                  Medlemskap i <strong>minst en</strong> av dessa servrar ger
                  behörighet att logga in på itmc.se.
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                <form onSubmit={handleAddGuild} className="flex gap-2">
                  <Input
                    placeholder="Namn (valfritt)"
                    value={newGuildName}
                    onChange={(e) => setNewGuildName(e.target.value)}
                  />
                  <Input
                    placeholder="Server-ID (Guild ID)"
                    value={newGuildId}
                    onChange={(e) => setNewGuildId(e.target.value)}
                    required
                  />
                  <Button type="submit" disabled={addingGuild}>
                    <Plus className="size-4" />
                  </Button>
                </form>

                {settings?.guilds.length === 0 ? (
                  <p className="text-xs text-muted-foreground">
                    Inga Discord-servrar tillagda ännu.
                  </p>
                ) : (
                  <div className="divide-y rounded-lg border">
                    {settings?.guilds.map((g) => (
                      <div
                        key={g.guild_id}
                        className="flex items-center justify-between p-3"
                      >
                        <div>
                          <div className="text-sm font-medium">
                            {g.name || "Namnlös server"}
                          </div>
                          <div className="font-mono text-xs text-muted-foreground">
                            {g.guild_id} · Tillagd {formatDateTime(g.added_at)}
                          </div>
                        </div>
                        <Button
                          size="sm"
                          variant="ghost"
                          className="text-destructive hover:text-destructive"
                          onClick={() => handleDeleteGuild(g.guild_id)}
                        >
                          <Trash2 className="size-4" />
                        </Button>
                      </div>
                    ))}
                  </div>
                )}
              </CardContent>
            </Card>
          </div>

          {/* Discord Test Tools */}
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2 text-base">
                <Activity className="size-4 text-primary" />
                Testverktyg för Discord
              </CardTitle>
              <CardDescription>
                Verifiera att boten fungerar och har åtkomst till rätt servrar.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="flex flex-wrap gap-2">
                <Button
                  variant="outline"
                  onClick={handleTestBot}
                  disabled={testingDiscord}
                >
                  Testa Bot-anslutning
                </Button>
                <Button
                  variant="outline"
                  onClick={handleTestGuilds}
                  disabled={testingDiscord}
                >
                  Testa alla Discord-servrar
                </Button>
              </div>

              {botTestResult && (
                <Alert variant={botTestResult.ok ? "default" : "destructive"}>
                  <AlertTitle>
                    {botTestResult.ok
                      ? "Bot-anslutning lyckades"
                      : "Bot-test misslyckades"}
                  </AlertTitle>
                  <AlertDescription>
                    {botTestResult.ok
                      ? `Inloggad som boten ${botTestResult.username} (ID: ${botTestResult.bot_id}).`
                      : botTestResult.error}
                  </AlertDescription>
                </Alert>
              )}

              {guildTestResults && (
                <div className="space-y-2">
                  {guildTestResults.map((r) => (
                    <div
                      key={r.guild_id}
                      className="flex items-center justify-between rounded-md border p-3 text-sm"
                    >
                      <div className="flex items-center gap-2">
                        {r.ok ? (
                          <CheckCircle2 className="size-4 text-primary" />
                        ) : (
                          <XCircle className="size-4 text-destructive" />
                        )}
                        <span className="font-medium">
                          {r.name || r.guild_id}
                        </span>
                        <span className="font-mono text-xs text-muted-foreground">
                          ({r.guild_id})
                        </span>
                      </div>
                      <span className="text-xs text-muted-foreground">
                        {r.ok
                          ? `OK · ca ${r.member_count ?? "?"} medlemmar`
                          : r.error}
                      </span>
                    </div>
                  ))}
                </div>
              )}

              <Separator />

              <form
                onSubmit={handleTestMember}
                className="flex flex-col gap-2 sm:flex-row sm:items-end max-w-lg"
              >
                <div className="flex-1 space-y-1.5">
                  <Label htmlFor="test-member-id">
                    Testa medlemskap för Discord-användar-ID
                  </Label>
                  <Input
                    id="test-member-id"
                    placeholder="t.ex. 123456789012345678"
                    value={testMemberId}
                    onChange={(e) => setTestMemberId(e.target.value)}
                  />
                </div>
                <Button
                  type="submit"
                  variant="outline"
                  disabled={testingDiscord}
                >
                  Kontrollera
                </Button>
              </form>

              {memberTestResult && (
                <Alert
                  variant={memberTestResult.allowed ? "default" : "destructive"}
                >
                  <AlertTitle>
                    {memberTestResult.allowed
                      ? "Godkänd: Användaren är medlem"
                      : "Nekad: Användaren hittades inte i någon konfigurerad server"}
                  </AlertTitle>
                  <AlertDescription>
                    <ul className="mt-1 space-y-1 text-xs">
                      {memberTestResult.results.map((r) => (
                        <li key={r.guild_id}>
                          <strong>{r.name || r.guild_id}:</strong>{" "}
                          {r.error
                            ? `Fel: ${r.error}`
                            : r.member
                              ? "Medlem"
                              : "Ej medlem"}
                        </li>
                      ))}
                    </ul>
                  </AlertDescription>
                </Alert>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        {/* MC SERVERS TAB */}
        <TabsContent value="servers" className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">
                Lägg till Minecraft-serverinstans
              </CardTitle>
              <CardDescription>
                Alla anslutna servrar synkroniseras i realtid mot samma vitlista
                via WebSocket (
                <code className="font-mono">{wsPublicUrl}</code>).
              </CardDescription>
            </CardHeader>
            <CardContent>
              <form
                onSubmit={handleCreateServer}
                className="flex flex-col gap-3 sm:flex-row"
              >
                <Input
                  placeholder="Servernamn (t.ex. ATM10, Vanilla 26.3)"
                  value={newServerName}
                  onChange={(e) => setNewServerName(e.target.value)}
                  required
                />
                <Input
                  placeholder="Beskrivning (valfritt)"
                  value={newServerDesc}
                  onChange={(e) => setNewServerDesc(e.target.value)}
                />
                <Button type="submit" disabled={creatingServer}>
                  {creatingServer ? (
                    <Loader2 className="mr-2 size-4 animate-spin" />
                  ) : (
                    <Plus className="mr-2 size-4" />
                  )}
                  Skapa & generera token
                </Button>
              </form>
            </CardContent>
          </Card>

          <div className="space-y-3">
            {servers.length === 0 ? (
              <Card>
                <CardContent className="py-10 text-center text-sm text-muted-foreground">
                  Inga Minecraft-servrar registrerade ännu.
                </CardContent>
              </Card>
            ) : (
              servers.map((srv) => (
                <Card key={srv.id}>
                  <CardContent className="flex flex-col justify-between gap-4 lg:flex-row lg:items-center">
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-semibold">{srv.name}</span>
                        {srv.live?.connected ? (
                          <Badge className="gap-1">
                            <Wifi className="size-3" />
                            Ansluten
                          </Badge>
                        ) : (
                          <Badge variant="secondary" className="gap-1">
                            <WifiOff className="size-3" />
                            Frånkopplad
                          </Badge>
                        )}
                        {srv.live?.loader && (
                          <Badge variant="outline">
                            {srv.live.loader} {srv.live.minecraft_version}
                            {srv.live.mod_version ? ` · v${srv.live.mod_version}` : ""}
                          </Badge>
                        )}
                        {srv.live?.connected && (
                          <Badge variant="outline">
                            {srv.live.online_players} spelare online
                          </Badge>
                        )}
                      </div>
                      {srv.description && (
                        <p className="text-xs text-muted-foreground">
                          {srv.description}
                        </p>
                      )}
                      <div className="flex flex-wrap gap-x-4 gap-y-1 font-mono text-xs text-muted-foreground">
                        <span>Token: {srv.token_prefix}…</span>
                        <span>Roterad: {formatDateTime(srv.rotated_at)}</span>
                        <span>
                          Senast ansluten:{" "}
                          {formatDateTime(
                            srv.live?.connected_at || srv.last_connected_at
                          )}
                        </span>
                      </div>
                    </div>

                    <div className="flex shrink-0 flex-wrap items-center gap-2 lg:flex-nowrap">
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={!srv.live?.connected}
                        onClick={() => handlePingServer(srv)}
                      >
                        <Activity className="mr-1.5 size-3.5" />
                        Testa ping
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={!srv.live?.connected}
                        onClick={() => handleSyncServer(srv)}
                      >
                        <RefreshCw className="mr-1.5 size-3.5" />
                        Synka nu
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => handleRotateServer(srv)}
                      >
                        <RotateCw className="mr-1.5 size-3.5" />
                        Rotera token
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        className="text-destructive hover:text-destructive"
                        onClick={() => handleDeleteServer(srv)}
                      >
                        <Trash2 className="size-4" />
                      </Button>
                    </div>
                  </CardContent>
                </Card>
              ))
            )}
          </div>
        </TabsContent>

        {/* NTFY NOTIFICATIONS TAB */}
        <TabsContent value="ntfy" className="space-y-6">
          <Card>
            <CardHeader>
              <div className="flex items-center justify-between gap-2">
                <div>
                  <CardTitle className="flex items-center gap-2 text-base">
                    <Bell className="size-4 text-primary" />
                    ntfy-notiser vid nya gästinbjudningar
                  </CardTitle>
                  <CardDescription>
                    Koppla en egen ntfy-instans (eller{" "}
                    <code className="font-mono">https://ntfy.sh</code>) för att
                    få en pushnotis så fort en IT-medlem lägger till en ny gäst.
                  </CardDescription>
                </div>
                <Badge variant={ntfyEnabled ? "default" : "secondary"}>
                  {ntfyEnabled ? "Aktiv" : "Inaktiv"}
                </Badge>
              </div>
            </CardHeader>
            <CardContent className="space-y-5">
              <form
                onSubmit={(e) => void handleSaveNtfy(e, false)}
                className="space-y-4 max-w-lg"
              >
                <div className="flex items-center justify-between rounded-lg border p-3.5">
                  <div className="space-y-0.5">
                    <Label htmlFor="ntfy-enabled">
                      Aktivera gästnotiser
                    </Label>
                    <p className="text-xs text-muted-foreground">
                      Skickar gästens MC-namn, program, alumnstatus och värd.
                    </p>
                  </div>
                  <Switch
                    id="ntfy-enabled"
                    checked={ntfyEnabled}
                    onCheckedChange={setNtfyEnabled}
                  />
                </div>

                <div className="space-y-2">
                  <Label htmlFor="ntfy-url">ntfy Server-URL</Label>
                  <Input
                    id="ntfy-url"
                    type="url"
                    value={ntfyServerUrl}
                    onChange={(e) => setNtfyServerUrl(e.target.value)}
                    placeholder="https://ntfy.sh"
                    required
                  />
                </div>

                <div className="space-y-2">
                  <Label htmlFor="ntfy-topic">Topic</Label>
                  <Input
                    id="ntfy-topic"
                    value={ntfyTopic}
                    onChange={(e) => setNtfyTopic(e.target.value)}
                    placeholder="t.ex. itmc-gaster"
                    required={ntfyEnabled}
                  />
                </div>

                <div className="space-y-2">
                  <div className="flex items-center justify-between">
                    <Label htmlFor="ntfy-token">
                      Access Token (valfritt)
                    </Label>
                    {settings?.ntfy?.token_set && (
                      <div className="flex items-center gap-2">
                        <Badge variant="secondary">Sparad</Badge>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          className="h-6 px-2 text-xs text-destructive hover:text-destructive"
                          disabled={savingNtfy}
                          onClick={(e) => void handleSaveNtfy(e, true)}
                        >
                          Rensa token
                        </Button>
                      </div>
                    )}
                  </div>
                  <Input
                    id="ntfy-token"
                    type="password"
                    value={ntfyToken}
                    onChange={(e) => setNtfyToken(e.target.value)}
                    placeholder={
                      settings?.ntfy?.token_set
                        ? "Lämna tomt för att behålla nuvarande token"
                        : "tk_... (lämna tomt för öppet topic)"
                    }
                  />
                </div>

                <div className="space-y-2">
                  <Label htmlFor="ntfy-priority">Prioritet</Label>
                  <select
                    id="ntfy-priority"
                    value={ntfyPriority}
                    onChange={(e) => setNtfyPriority(e.target.value)}
                    className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm shadow-xs transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                  >
                    <option value="1">1 — Lägsta</option>
                    <option value="2">2 — Låg</option>
                    <option value="3">3 — Normal (standard)</option>
                    <option value="4">4 — Hög</option>
                    <option value="5">5 — Max / brådskande</option>
                  </select>
                </div>

                <div className="flex flex-wrap gap-2 pt-1">
                  <Button type="submit" disabled={savingNtfy}>
                    {savingNtfy && (
                      <Loader2 className="mr-2 size-4 animate-spin" />
                    )}
                    Spara inställningar
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    disabled={testingNtfy || !ntfyTopic.trim()}
                    onClick={() => void handleTestNtfy()}
                  >
                    {testingNtfy ? (
                      <Loader2 className="mr-2 size-4 animate-spin" />
                    ) : (
                      <Send className="mr-2 size-4" />
                    )}
                    Skicka testnotis
                  </Button>
                </div>
              </form>

              {ntfyTestResult && (
                <Alert
                  variant={ntfyTestResult.ok ? "default" : "destructive"}
                  className="max-w-lg"
                >
                  <AlertTitle>
                    {ntfyTestResult.ok
                      ? "Testnotis skickad!"
                      : "Kunde inte skicka testnotis"}
                  </AlertTitle>
                  <AlertDescription>
                    {ntfyTestResult.ok
                      ? `Meddelandet levererades till ${ntfyServerUrl}/${ntfyTopic}.`
                      : ntfyTestResult.error}
                  </AlertDescription>
                </Alert>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        {/* PASSKEYS TAB */}
        <TabsContent value="passkeys" className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">
                Lägg till FIDO2-säkerhetsnyckel / passkey
              </CardTitle>
              <CardDescription>
                Registrera reservnycklar (t.ex. extra YubiKey). Du kan ta bort
                nycklar så länge minst en finns kvar.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <form
                onSubmit={handleAddPasskey}
                className="flex flex-col gap-3 sm:flex-row max-w-lg"
              >
                <Input
                  placeholder="Namn på nyckel (t.ex. YubiKey reserv)"
                  value={newKeyLabel}
                  onChange={(e) => setNewKeyLabel(e.target.value)}
                  required
                />
                <Button type="submit" disabled={addingKey}>
                  {addingKey ? (
                    <Loader2 className="mr-2 size-4 animate-spin" />
                  ) : (
                    <KeyRound className="mr-2 size-4" />
                  )}
                  Registrera nyckel
                </Button>
              </form>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">
                Registrerade säkerhetsnycklar ({passkeys.length})
              </CardTitle>
            </CardHeader>
            <CardContent>
              <div className="divide-y rounded-lg border">
                {passkeys.map((pk) => (
                  <div
                    key={pk.id}
                    className="flex flex-col justify-between gap-3 p-4 sm:flex-row sm:items-center"
                  >
                    <div>
                      <div className="font-medium">{pk.label}</div>
                      <div className="font-mono text-xs text-muted-foreground">
                        Registrerad: {formatDateTime(pk.created_at)} · Senast
                        använd: {formatDateTime(pk.last_used_at)}
                      </div>
                    </div>
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-destructive hover:text-destructive"
                      disabled={passkeys.length <= 1}
                      title={
                        passkeys.length <= 1
                          ? "Minst en säkerhetsnyckel måste finnas kvar"
                          : "Ta bort säkerhetsnyckel"
                      }
                      onClick={() => handleDeletePasskey(pk)}
                    >
                      <Trash2 className="mr-1.5 size-4" />
                      Ta bort
                    </Button>
                  </div>
                ))}
              </div>
            </CardContent>
          </Card>
        </TabsContent>

        {/* AUDIT LOG TAB */}
        <TabsContent value="audit">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">
                Senaste händelser ({audit.length})
              </CardTitle>
            </CardHeader>
            <CardContent className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Tidpunkt</TableHead>
                    <TableHead>Aktör</TableHead>
                    <TableHead>Händelse</TableHead>
                    <TableHead>Mål</TableHead>
                    <TableHead>Detaljer</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {audit.length === 0 ? (
                    <TableRow>
                      <TableCell
                        colSpan={5}
                        className="text-center text-muted-foreground"
                      >
                        Inga loggade händelser ännu.
                      </TableCell>
                    </TableRow>
                  ) : (
                    audit.map((a) => (
                      <TableRow key={a.id}>
                        <TableCell className="whitespace-nowrap font-mono text-xs">
                          {formatDateTime(a.created_at)}
                        </TableCell>
                        <TableCell className="text-xs">
                          <Badge variant="outline" className="mr-1.5">
                            {a.actor_type}
                          </Badge>
                          {a.actor_name || a.actor_id}
                        </TableCell>
                        <TableCell className="font-mono text-xs">
                          {a.action}
                        </TableCell>
                        <TableCell className="text-xs">
                          {a.target_name || a.target_uuid || "—"}
                        </TableCell>
                        <TableCell className="text-xs text-muted-foreground">
                          {a.details || "—"}
                        </TableCell>
                      </TableRow>
                    ))
                  )}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </TabsContent>
      </Tabs>

      {/* One-time Token / TOML Config Dialog */}
      <Dialog
        open={tokenModal !== null}
        onOpenChange={(open) => {
          if (!open) setTokenModal(null);
        }}
      >
        <DialogContent className="sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>
              Server-token för {tokenModal?.serverName}
            </DialogTitle>
            <DialogDescription>
              Spara denna konfiguration nu — token visas bara{" "}
              <strong>en enda gång</strong> och lagras hashat i databasen.
            </DialogDescription>
          </DialogHeader>

          <div className="space-y-3">
            <Label>config/itmc.toml</Label>
            <pre className="overflow-x-auto rounded-lg border bg-muted p-3 font-mono text-xs">
              {tomlSnippet}
            </pre>
            <div className="flex gap-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => copyText(tomlSnippet, "TOML-konfiguration kopierad")}
              >
                <Copy className="mr-1.5 size-3.5" />
                Kopiera itmc.toml
              </Button>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() =>
                  copyText(tokenModal?.token || "", "Token kopierad")
                }
              >
                <Copy className="mr-1.5 size-3.5" />
                Kopiera enbart token
              </Button>
            </div>
          </div>

          <DialogFooter>
            <Button type="button" onClick={() => setTokenModal(null)}>
              Jag har sparat konfigurationen
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
