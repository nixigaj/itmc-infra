import React, { useState } from "react";
import { KeyRound, Loader2, Shield } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { performWebAuthnLogin } from "@/lib/webauthn";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";

interface AdminLoginPageProps {
  onSuccess: () => void;
}

export function AdminLoginPage({ onSuccess }: AdminLoginPageProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleLogin = async () => {
    setError(null);
    setBusy(true);
    try {
      const begin = await apiFetch<{ challenge_id: string; options: unknown }>(
        "/api/admin/auth/begin",
        { method: "POST" }
      );
      const assertion = await performWebAuthnLogin(begin.options);
      await apiFetch("/api/admin/auth/finish", {
        method: "POST",
        headers: { "X-WebAuthn-Challenge": begin.challenge_id },
        body: JSON.stringify(assertion),
      });
      toast.success("Inloggad som administratör");
      onSuccess();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Inloggningen misslyckades"
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="mx-auto max-w-md py-12">
      <Card>
        <CardHeader>
          <div className="mb-2 flex size-11 items-center justify-center rounded-lg bg-primary/15 text-primary">
            <Shield className="size-6" />
          </div>
          <CardTitle className="text-xl">Administratörsinloggning</CardTitle>
          <CardDescription>
            Verifiera din identitet med en registrerad FIDO2-säkerhetsnyckel
            eller passkey.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {error && (
            <Alert variant="destructive">
              <AlertTitle>Inloggning misslyckades</AlertTitle>
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <Button
            type="button"
            size="lg"
            className="w-full"
            onClick={handleLogin}
            disabled={busy}
          >
            {busy ? (
              <>
                <Loader2 className="mr-2 size-4 animate-spin" />
                Väntar på säkerhetsnyckel...
              </>
            ) : (
              <>
                <KeyRound className="mr-2 size-4" />
                Logga in med säkerhetsnyckel
              </>
            )}
          </Button>
        </CardContent>
      </Card>
    </div>
  );
}
