// Base64URL helpers for WebAuthn / FIDO2 browser API

function base64urlToBuffer(value: string): ArrayBuffer {
  const padded = value.replace(/-/g, "+").replace(/_/g, "/");
  const padLen = (4 - (padded.length % 4)) % 4;
  const base64 = padded + "=".repeat(padLen);
  const bin = atob(base64);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) {
    bytes[i] = bin.charCodeAt(i);
  }
  return bytes.buffer;
}

function bufferToBase64url(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  let bin = "";
  for (let i = 0; i < bytes.byteLength; i++) {
    bin += String.fromCharCode(bytes[i]);
  }
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

/* eslint-disable @typescript-eslint/no-explicit-any */
export async function performWebAuthnRegistration(options: any): Promise<any> {
  if (!window.PublicKeyCredential || !navigator.credentials?.create) {
    throw new Error(
      "Din webbläsare saknar stöd för WebAuthn / FIDO2 eller så saknas HTTPS."
    );
  }

  const pubKey = { ...options.publicKey };
  pubKey.challenge = base64urlToBuffer(pubKey.challenge);
  pubKey.user = {
    ...pubKey.user,
    id: base64urlToBuffer(pubKey.user.id),
  };
  if (Array.isArray(pubKey.excludeCredentials)) {
    pubKey.excludeCredentials = pubKey.excludeCredentials.map((c: any) => ({
      ...c,
      id: base64urlToBuffer(c.id),
    }));
  }

  const credential = (await navigator.credentials.create({
    publicKey: pubKey,
  })) as PublicKeyCredential | null;

  if (!credential) {
    throw new Error("Registreringen avbröts");
  }

  const response = credential.response as AuthenticatorAttestationResponse;
  return {
    id: credential.id,
    rawId: bufferToBase64url(credential.rawId),
    type: credential.type,
    authenticatorAttachment: (credential as any).authenticatorAttachment,
    response: {
      attestationObject: bufferToBase64url(response.attestationObject),
      clientDataJSON: bufferToBase64url(response.clientDataJSON),
      transports: response.getTransports ? response.getTransports() : undefined,
    },
  };
}

export async function performWebAuthnLogin(options: any): Promise<any> {
  if (!window.PublicKeyCredential || !navigator.credentials?.get) {
    throw new Error(
      "Din webbläsare saknar stöd för WebAuthn / FIDO2 eller så saknas HTTPS."
    );
  }

  const pubKey = { ...options.publicKey };
  pubKey.challenge = base64urlToBuffer(pubKey.challenge);
  if (Array.isArray(pubKey.allowCredentials)) {
    pubKey.allowCredentials = pubKey.allowCredentials.map((c: any) => ({
      ...c,
      id: base64urlToBuffer(c.id),
    }));
  }

  const credential = (await navigator.credentials.get({
    publicKey: pubKey,
  })) as PublicKeyCredential | null;

  if (!credential) {
    throw new Error("Inloggningen avbröts");
  }

  const response = credential.response as AuthenticatorAssertionResponse;
  return {
    id: credential.id,
    rawId: bufferToBase64url(credential.rawId),
    type: credential.type,
    authenticatorAttachment: (credential as any).authenticatorAttachment,
    response: {
      authenticatorData: bufferToBase64url(response.authenticatorData),
      clientDataJSON: bufferToBase64url(response.clientDataJSON),
      signature: bufferToBase64url(response.signature),
      userHandle: response.userHandle
        ? bufferToBase64url(response.userHandle)
        : undefined,
    },
  };
}
