import React, { useState } from "react";
import { KeyRound, Loader2, ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { performWebAuthnRegistration } from "@/lib/webauthn";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

interface SetupPageProps {
  rpId: string;
  onComplete: () => void;
}

export function SetupPage({ rpId, onComplete }: SetupPageProps) {
  const [label, setLabel] = useState("YubiKey / Primär nyckel");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const begin = await apiFetch<{ challenge_id: string; options: unknown }>(
        "/api/setup/webauthn/begin",
        {
          method: "POST",
          body: JSON.stringify({ label: label.trim() || "Primär säkerhetsnyckel" }),
        }
      );

      const attestation = await performWebAuthnRegistration(begin.options);

      await apiFetch("/api/setup/webauthn/finish", {
        method: "POST",
        headers: { "X-WebAuthn-Challenge": begin.challenge_id },
        body: JSON.stringify(attestation),
      });

      toast.success("Säkerhetsnyckel registrerad! Växlar till administratörspanelen.");
      onComplete();
    } catch (err) {
      const msg =
        err instanceof Error
          ? err.message
          : "Kunde inte registrera säkerhetsnyckeln";
      setError(msg);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="mx-auto max-w-lg py-8">
      <Card>
        <CardHeader>
          <div className="mb-2 flex size-11 items-center justify-center rounded-lg bg-primary/15 text-primary">
            <ShieldCheck className="size-6" />
          </div>
          <CardTitle className="text-xl">Första installationen</CardTitle>
          <CardDescription>
            Registrera en FIDO2/WebAuthn-säkerhetsnyckel (t.ex. YubiKey eller
            passkey) för administratörsåtkomst. När nyckeln har registrerats
            övergår webbplatsen till normalläge.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {error && (
            <Alert variant="destructive">
              <AlertTitle>Registrering misslyckades</AlertTitle>
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          <form onSubmit={handleRegister} className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="key-label">Namn på säkerhetsnyckel</Label>
              <Input
                id="key-label"
                value={label}
                onChange={(e) => setLabel(e.target.value)}
                placeholder="t.ex. YubiKey 5C USB-C"
                maxLength={80}
                required
              />
              <p className="text-xs text-muted-foreground">
                WebAuthn RP ID: <code className="font-mono">{rpId}</code>. Du
                kan lägga till fler nycklar senare i adminpanelen.
              </p>
            </div>

            <Button type="submit" className="w-full" disabled={busy}>
              {busy ? (
                <>
                  <Loader2 className="mr-2 size-4 animate-spin" />
                  Väntar på säkerhetsnyckel...
                </>
              ) : (
                <>
                  <KeyRound className="mr-2 size-4" />
                  Registrera FIDO2-nyckel & slutför setup
                </>
              )}
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
