import React, { useEffect, useState } from "react";
import {
  CheckCircle2,
  Copy,
  ExternalLink,
  Gamepad2,
  Loader2,
  LogOut,
  MessageSquare,
  Plus,
  ShieldAlert,
  Trash2,
  UserPlus,
  Users,
} from "lucide-react";
import { toast } from "sonner";
import { apiFetch, type BootstrapInfo, type MeResponse } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Separator } from "@/components/ui/separator";
import { Switch } from "@/components/ui/switch";

interface UserPortalPageProps {
  bootstrap: BootstrapInfo;
  onRefreshBootstrap: () => void;
}

const errorMessages: Record<string, string> = {
  discord_denied: "Discord-inloggningen avbröts.",
  invalid_state: "Ogiltig inloggningssession. Försök logga in igen.",
  missing_code: "Saknar auktoriseringskod från Discord.",
  discord_not_configured:
    "Discord-inloggning är inte konfigurerad ännu. Kontakta en administratör.",
  discord_no_guilds:
    "Inga Discord-servrar är konfigurerade ännu. Kontakta en administratör.",
  discord_exchange_failed:
    "Kunde inte slutföra inloggningen mot Discord. Försök igen.",
  discord_user_failed: "Kunde inte hämta din Discord-profil.",
  not_in_guild:
    "Ditt Discord-konto verkar inte vara medlem i någon av de godkända IT-servrarna.",
  server_error: "Ett oväntat serverfel inträffade. Försök igen.",
};

export function UserPortalPage({
  bootstrap,
  onRefreshBootstrap,
}: UserPortalPageProps) {
  const [me, setMe] = useState<MeResponse | null>(null);
  const [loading, setLoading] = useState(bootstrap.user_logged_in);
  const [mcInput, setMcInput] = useState("");
  const [savingMc, setSavingMc] = useState(false);
  const [removingMc, setRemovingMc] = useState(false);

  // Guest modal state
  const [guestOpen, setGuestOpen] = useState(false);
  const [guestUsername, setGuestUsername] = useState("");
  const [guestProgramme, setGuestProgramme] = useState("");
  const [guestAlumni, setGuestAlumni] = useState(false);
  const [guestPledge, setGuestPledge] = useState(false);
  const [addingGuest, setAddingGuest] = useState(false);
  const [deletingGuestId, setDeletingGuestId] = useState<string | null>(null);

  const urlError = new URLSearchParams(window.location.search).get("error");

  const loadMe = async () => {
    setLoading(true);
    try {
      const data = await apiFetch<MeResponse>("/api/me");
      setMe(data);
      setMcInput(data.user.mc_username || "");
    } catch {
      setMe(null);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (bootstrap.user_logged_in) {
      void loadMe();
    } else {
      setMe(null);
      setLoading(false);
    }
  }, [bootstrap.user_logged_in]);

  const handleSaveMc = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!mcInput.trim()) return;
    setSavingMc(true);
    try {
      const res = await apiFetch<{ user: MeResponse["user"] }>(
        "/api/me/minecraft",
        {
          method: "PUT",
          body: JSON.stringify({ username: mcInput.trim() }),
        }
      );
      setMe((prev) => (prev ? { ...prev, user: res.user } : prev));
      setMcInput(res.user.mc_username);
      toast.success(
        `Minecraft-kontot ${res.user.mc_username} är nu vitlistat!`
      );
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : "Kunde inte spara användarnamn"
      );
    } finally {
      setSavingMc(false);
    }
  };

  const handleRemoveMc = async () => {
    setRemovingMc(true);
    try {
      const res = await apiFetch<{ user: MeResponse["user"] }>(
        "/api/me/minecraft",
        { method: "DELETE" }
      );
      setMe((prev) => (prev ? { ...prev, user: res.user } : prev));
      setMcInput("");
      toast.success("Ditt Minecraft-konto har tagits bort från vitlistan.");
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : "Kunde inte ta bort konto"
      );
    } finally {
      setRemovingMc(false);
    }
  };

  const handleAddGuest = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!guestPledge) {
      toast.error("Du måste godkänna försäkran först.");
      return;
    }
    setAddingGuest(true);
    try {
      const res = await apiFetch<{ guest: MeResponse["guests"][number] }>(
        "/api/me/guests",
        {
          method: "POST",
          body: JSON.stringify({
            username: guestUsername.trim(),
            programme: guestProgramme.trim(),
            is_alumni: guestAlumni,
            pledge_accepted: guestPledge,
          }),
        }
      );
      setMe((prev) =>
        prev ? { ...prev, guests: [...prev.guests, res.guest] } : prev
      );
      setGuestUsername("");
      setGuestProgramme("");
      setGuestAlumni(false);
      setGuestPledge(false);
      setGuestOpen(false);
      toast.success(`${res.guest.mc_username} har lagts till på vitlistan!`);
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : "Kunde inte lägga till gäst"
      );
    } finally {
      setAddingGuest(false);
    }
  };

  const handleDeleteGuest = async (id: string, name: string) => {
    setDeletingGuestId(id);
    try {
      await apiFetch(`/api/me/guests/${encodeURIComponent(id)}`, {
        method: "DELETE",
      });
      setMe((prev) =>
        prev
          ? { ...prev, guests: prev.guests.filter((g) => g.id !== id) }
          : prev
      );
      toast.success(`${name} har tagits bort från vitlistan.`);
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : "Kunde inte ta bort gäst"
      );
    } finally {
      setDeletingGuestId(null);
    }
  };

  const handleLogout = async () => {
    await apiFetch("/api/auth/logout", { method: "POST" });
    setMe(null);
    onRefreshBootstrap();
    toast.success("Du har loggats ut.");
  };

  if (loading) {
    return (
      <div className="flex items-center justify-center py-20 text-muted-foreground">
        <Loader2 className="mr-2 size-5 animate-spin" />
        Laddar...
      </div>
    );
  }

  if (!me) {
    return (
      <div className="mx-auto max-w-xl space-y-6 py-6">
        {urlError && (
          <Alert variant="destructive">
            <ShieldAlert className="size-4" />
            <AlertTitle>Inloggningen misslyckades</AlertTitle>
            <AlertDescription>
              {errorMessages[urlError] || "Ett okänt fel uppstod."}
            </AlertDescription>
          </Alert>
        )}

        <Card>
          <CardHeader>
            <div className="mb-2 flex items-center gap-3">
              <img
                src="/icon.svg"
                alt="ITMC"
                width={40}
                height={40}
                className="size-10 rounded-md"
              />
              <div>
                <CardTitle className="text-2xl">
                  Välkommen till ITMC
                </CardTitle>
                <CardDescription>
                  Vitlista för IT-programmets Minecraft-servrar vid Uppsala
                  universitet
                </CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-5">
            <p className="text-sm leading-relaxed text-muted-foreground">
              Logga in med ditt Discord-konto för att registrera ditt
              Minecraft-användarnamn och bjuda in bekanta från Uppsala
              universitet.
            </p>

            <div className="rounded-lg border bg-muted/40 p-3.5 text-xs leading-relaxed text-muted-foreground">
              <strong className="font-medium text-foreground">
                Integritetsvänlig verifiering:
              </strong>{" "}
              Vi begär endast din grundläggande Discord-identitet (
              <code className="font-mono">identify</code>) och ser{" "}
              <strong>inte</strong> vilka andra Discord-servrar du är med i. Vår
              bot kontrollerar endast om du är medlem i IT:s Discord-server.
            </div>

            {!bootstrap.discord_configured ? (
              <Alert>
                <AlertTitle>Inte färdigkonfigurerad ännu</AlertTitle>
                <AlertDescription>
                  Discord-inloggningen har inte ställts in av en administratör
                  ännu.
                </AlertDescription>
              </Alert>
            ) : (
              <a
                href="/api/auth/discord/login"
                className={buttonVariants({ size: "lg", className: "w-full" })}
              >
                Logga in med Discord
                <ExternalLink className="ml-2 size-4" />
              </a>
            )}
          </CardContent>
        </Card>
      </div>
    );
  }

  const displayName = me.user.discord_global_name || me.user.discord_username;
  const remainingGuests = Math.max(0, me.max_guests - me.guests.length);

  return (
    <div className="space-y-6">
      <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">
            Hej, {displayName}!
          </h1>
          <p className="text-sm text-muted-foreground">
            Inloggad via Discord som{" "}
            <span className="font-mono text-foreground">
              @{me.user.discord_username}
            </span>
          </p>
        </div>
        <Button variant="outline" size="sm" onClick={handleLogout}>
          <LogOut className="mr-2 size-4" />
          Logga ut
        </Button>
      </div>

      {/* Own Minecraft Account */}
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between gap-2">
            <div>
              <CardTitle className="flex items-center gap-2 text-lg">
                <Gamepad2 className="size-5 text-primary" />
                Ditt Minecraft-konto
              </CardTitle>
              <CardDescription>
                Ange ditt Java Edition-användarnamn. Ändringar synkroniseras
                omedelbart till alla anslutna servrar.
              </CardDescription>
            </div>
            {me.user.mc_uuid ? (
              <Badge className="gap-1">
                <CheckCircle2 className="size-3.5" />
                Vitlistad
              </Badge>
            ) : (
              <Badge variant="secondary">Ej registrerad</Badge>
            )}
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          {me.user.mc_uuid && (
            <div className="flex flex-col justify-between gap-4 rounded-lg border bg-muted/30 p-4 sm:flex-row sm:items-center">
              <div className="flex items-center gap-3">
                <img
                  src={`https://mc-heads.net/avatar/${me.user.mc_uuid}/48`}
                  alt={me.user.mc_username}
                  width={44}
                  height={44}
                  className="size-11 rounded-md border bg-muted"
                />
                <div>
                  <div className="font-semibold">{me.user.mc_username}</div>
                  <div className="font-mono text-xs text-muted-foreground">
                    {me.user.mc_uuid}
                  </div>
                  <div className="mt-0.5 text-xs text-muted-foreground">
                    Senast sedd på server:{" "}
                    {formatDateTime(me.user.mc_last_seen_at)}
                  </div>
                </div>
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={handleRemoveMc}
                disabled={removingMc}
                className="text-destructive hover:text-destructive"
              >
                {removingMc ? (
                  <Loader2 className="mr-2 size-4 animate-spin" />
                ) : (
                  <Trash2 className="mr-2 size-4" />
                )}
                Ta bort vitlistning
              </Button>
            </div>
          )}

          <form
            onSubmit={handleSaveMc}
            className="flex flex-col gap-3 sm:flex-row"
          >
            <div className="flex-1">
              <Label htmlFor="mc-username" className="sr-only">
                Minecraft-användarnamn
              </Label>
              <Input
                id="mc-username"
                placeholder="Ditt Minecraft-användarnamn..."
                value={mcInput}
                onChange={(e) => setMcInput(e.target.value)}
                maxLength={16}
                required
              />
            </div>
            <Button type="submit" disabled={savingMc}>
              {savingMc ? (
                <>
                  <Loader2 className="mr-2 size-4 animate-spin" />
                  Verifierar hos Mojang...
                </>
              ) : me.user.mc_uuid ? (
                "Uppdatera konto"
              ) : (
                "Lägg till på vitlistan"
              )}
            </Button>
          </form>
        </CardContent>
      </Card>

      {/* Dedicated ITMC Discord Invite Link */}
      {me.discord_invite_url && (
        <Card>
          <CardHeader className="pb-3">
            <CardTitle className="flex items-center gap-2 text-lg">
              <MessageSquare className="size-5 text-primary" />
              ITMC Discord-server
            </CardTitle>
            <CardDescription>
              Dela denna inbjudningslänk med vänner du bjudit in till ITMC så de
              också kan gå med i Minecraft-chatten.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-3 sm:flex-row sm:items-center">
            <code className="flex-1 truncate rounded-md border bg-muted px-3 py-2 font-mono text-xs text-foreground">
              {me.discord_invite_url}
            </code>
            <div className="flex gap-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => {
                  navigator.clipboard.writeText(me.discord_invite_url).then(
                    () => toast.success("Inbjudningslänk kopierad!"),
                    () => toast.error("Kunde inte kopiera länk")
                  );
                }}
              >
                <Copy className="mr-1.5 size-4" />
                Kopiera länk
              </Button>
              <a
                href={me.discord_invite_url}
                target="_blank"
                rel="noreferrer"
                className={buttonVariants({ size: "sm" })}
              >
                Öppna
                <ExternalLink className="ml-1.5 size-3.5" />
              </a>
            </div>
          </CardContent>
        </Card>
      )}

      {/* Guests Section */}
      <Card>
        <CardHeader>
          <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
            <div>
              <CardTitle className="flex items-center gap-2 text-lg">
                <Users className="size-5 text-primary" />
                Gäster utanför IT-programmet
              </CardTitle>
              <CardDescription>
                Du kan lägga till vänner/bekanta som studerar, forskar eller är
                alumner vid Uppsala universitet ({me.guests.length} av{" "}
                {me.max_guests} använda).
              </CardDescription>
            </div>

            <Dialog open={guestOpen} onOpenChange={setGuestOpen}>
              <Button
                type="button"
                disabled={remainingGuests === 0}
                onClick={() => setGuestOpen(true)}
              >
                <UserPlus className="mr-2 size-4" />
                Lägg till gäst
              </Button>
              <DialogContent className="sm:max-w-lg">
                <DialogHeader>
                  <DialogTitle>Lägg till gäst på vitlistan</DialogTitle>
                  <DialogDescription>
                    Du ansvarar som värd för personer du lägger till. Tar du
                    bort en gäst kickas personen omedelbart från servern om den
                    är inloggad.
                  </DialogDescription>
                </DialogHeader>

                <form onSubmit={handleAddGuest} className="space-y-4">
                  <div className="space-y-2">
                    <Label htmlFor="guest-mc">Minecraft-användarnamn</Label>
                    <Input
                      id="guest-mc"
                      placeholder="t.ex. Steve"
                      value={guestUsername}
                      onChange={(e) => setGuestUsername(e.target.value)}
                      maxLength={16}
                      required
                    />
                  </div>

                  <div className="space-y-2">
                    <Label htmlFor="guest-programme">
                      Program vid Uppsala universitet
                    </Label>
                    <Input
                      id="guest-programme"
                      placeholder="t.ex. Kandidatprogram i datavetenskap, Civilingenjör STS..."
                      value={guestProgramme}
                      onChange={(e) => setGuestProgramme(e.target.value)}
                      maxLength={120}
                      required
                    />
                  </div>

                  <div className="flex items-center justify-between rounded-lg border p-3">
                    <div className="space-y-0.5">
                      <Label htmlFor="guest-alumni">Status vid UU</Label>
                      <p className="text-xs text-muted-foreground">
                        {guestAlumni
                          ? "Personen är alumn från Uppsala universitet"
                          : "Nuvarande student, doktorand eller forskare vid UU"}
                      </p>
                    </div>
                    <div className="flex items-center gap-2">
                      <span className="text-xs text-muted-foreground">
                        Alumn
                      </span>
                      <Switch
                        id="guest-alumni"
                        checked={guestAlumni}
                        onCheckedChange={setGuestAlumni}
                      />
                    </div>
                  </div>

                  <Separator />

                  <div className="flex items-start gap-3 rounded-lg border border-primary/30 bg-primary/5 p-4">
                    <Checkbox
                      id="guest-pledge"
                      checked={guestPledge}
                      onCheckedChange={(v) => setGuestPledge(v === true)}
                      className="mt-0.5 shrink-0"
                    />
                    <label
                      htmlFor="guest-pledge"
                      className="block cursor-pointer space-y-1.5 text-xs leading-relaxed select-none"
                    >
                      <div className="font-semibold text-foreground">
                        Jag försäkrar att:
                      </div>
                      <ol className="list-decimal space-y-1 pl-4 text-muted-foreground">
                        <li>
                          Personen är antingen{" "}
                          <strong className="text-foreground">alumn</strong>{" "}
                          eller{" "}
                          <strong className="text-foreground">
                            nuvarande student/doktorand/forskare
                          </strong>{" "}
                          vid Uppsala universitet.
                        </li>
                        <li>
                          Jag{" "}
                          <strong className="text-foreground">
                            känner personen personligen
                          </strong>{" "}
                          — inga tredjepartsutdelningar eller massinbjudningar.
                        </li>
                      </ol>
                    </label>
                  </div>

                  <DialogFooter>
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => setGuestOpen(false)}
                    >
                      Avbryt
                    </Button>
                    <Button
                      type="submit"
                      disabled={addingGuest || !guestPledge}
                    >
                      {addingGuest ? (
                        <>
                          <Loader2 className="mr-2 size-4 animate-spin" />
                          Lägger till...
                        </>
                      ) : (
                        <>
                          <Plus className="mr-2 size-4" />
                          Lägg till gäst
                        </>
                      )}
                    </Button>
                  </DialogFooter>
                </form>
              </DialogContent>
            </Dialog>
          </div>
        </CardHeader>

        <CardContent>
          {me.guests.length === 0 ? (
            <div className="rounded-lg border border-dashed py-10 text-center text-sm text-muted-foreground">
              Du har inte lagt till några gäster ännu.
            </div>
          ) : (
            <div className="divide-y rounded-lg border">
              {me.guests.map((g) => (
                <div
                  key={g.id}
                  className="flex flex-col justify-between gap-3 p-4 sm:flex-row sm:items-center"
                >
                  <div className="flex items-center gap-3">
                    <img
                      src={`https://mc-heads.net/avatar/${g.mc_uuid}/40`}
                      alt={g.mc_username}
                      width={40}
                      height={40}
                      className="size-10 rounded-md border bg-muted"
                    />
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-medium">{g.mc_username}</span>
                        <Badge variant={g.is_alumni ? "secondary" : "outline"}>
                          {g.is_alumni ? "Alumn" : "Nuvarande"}
                        </Badge>
                      </div>
                      <div className="text-xs text-muted-foreground">
                        {g.programme}
                      </div>
                      <div className="mt-0.5 text-xs text-muted-foreground">
                        Tillagd {formatDateTime(g.created_at)}
                        {g.mc_last_seen_at
                          ? ` · Senast sedd ${formatDateTime(g.mc_last_seen_at)}`
                          : ""}
                      </div>
                    </div>
                  </div>
                  <Button
                    variant="ghost"
                    size="sm"
                    className="text-destructive hover:text-destructive"
                    onClick={() => handleDeleteGuest(g.id, g.mc_username)}
                    disabled={deletingGuestId === g.id}
                  >
                    {deletingGuestId === g.id ? (
                      <Loader2 className="mr-1.5 size-4 animate-spin" />
                    ) : (
                      <Trash2 className="mr-1.5 size-4" />
                    )}
                    Ta bort
                  </Button>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
