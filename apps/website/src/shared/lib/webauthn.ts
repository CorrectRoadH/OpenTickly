export function isWebAuthnSupported(): boolean {
  return (
    typeof window !== "undefined" &&
    typeof window.PublicKeyCredential !== "undefined" &&
    typeof navigator !== "undefined" &&
    typeof navigator.credentials?.create === "function" &&
    typeof navigator.credentials?.get === "function"
  );
}

export function isWebAuthnCancelledError(error: unknown): boolean {
  if (typeof error !== "object" || error === null || !("name" in error)) {
    return false;
  }
  const name = (error as { name?: unknown }).name;
  return name === "NotAllowedError" || name === "AbortError";
}

export function encodeBase64Url(input: ArrayBuffer | Uint8Array): string {
  const bytes = input instanceof Uint8Array ? input : new Uint8Array(input);
  let binary = "";
  for (let i = 0; i < bytes.length; i += 1) {
    binary += String.fromCharCode(bytes[i]);
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/g, "");
}

export function decodeBase64Url(input: string): Uint8Array<ArrayBuffer> {
  const padded =
    input.replace(/-/g, "+").replace(/_/g, "/") + "=".repeat((4 - (input.length % 4)) % 4);
  const binary = atob(padded);
  const buffer = new ArrayBuffer(binary.length);
  const bytes = new Uint8Array(buffer);
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes;
}

type RawCredentialDescriptor = {
  id: string;
  transports?: AuthenticatorTransport[];
  type: PublicKeyCredentialType;
};

type RawCreationOptions = {
  publicKey: {
    attestation?: AttestationConveyancePreference;
    authenticatorSelection?: AuthenticatorSelectionCriteria;
    challenge: string;
    excludeCredentials?: RawCredentialDescriptor[];
    extensions?: AuthenticationExtensionsClientInputs;
    pubKeyCredParams: PublicKeyCredentialParameters[];
    rp: PublicKeyCredentialRpEntity;
    timeout?: number;
    user: {
      displayName: string;
      id: string;
      name: string;
    };
  };
};

type RawAssertionOptions = {
  publicKey: {
    allowCredentials?: RawCredentialDescriptor[];
    challenge: string;
    extensions?: AuthenticationExtensionsClientInputs;
    rpId?: string;
    timeout?: number;
    userVerification?: UserVerificationRequirement;
  };
};

export async function createPasskeyCredential(
  rawOptions: Record<string, unknown>,
): Promise<Record<string, unknown>> {
  const { publicKey } = rawOptions as unknown as RawCreationOptions;
  const credential = (await navigator.credentials.create({
    publicKey: {
      ...publicKey,
      challenge: decodeBase64Url(publicKey.challenge),
      excludeCredentials: publicKey.excludeCredentials?.map((desc) => ({
        ...desc,
        id: decodeBase64Url(desc.id),
      })),
      user: {
        ...publicKey.user,
        id: decodeBase64Url(publicKey.user.id),
      },
    },
  })) as PublicKeyCredential | null;

  if (!credential) {
    throw new DOMException("Passkey creation was cancelled.", "NotAllowedError");
  }
  const response = credential.response as AuthenticatorAttestationResponse;
  const transports =
    typeof response.getTransports === "function" ? response.getTransports() : undefined;

  return {
    authenticatorAttachment: credential.authenticatorAttachment ?? undefined,
    clientExtensionResults: credential.getClientExtensionResults?.() ?? {},
    id: credential.id,
    rawId: encodeBase64Url(credential.rawId),
    response: {
      attestationObject: encodeBase64Url(response.attestationObject),
      clientDataJSON: encodeBase64Url(response.clientDataJSON),
      ...(transports ? { transports } : {}),
    },
    type: credential.type,
  };
}

export async function getPasskeyAssertion(
  rawOptions: Record<string, unknown>,
): Promise<Record<string, unknown>> {
  const { publicKey } = rawOptions as unknown as RawAssertionOptions;
  const credential = (await navigator.credentials.get({
    publicKey: {
      ...publicKey,
      allowCredentials: publicKey.allowCredentials?.map((desc) => ({
        ...desc,
        id: decodeBase64Url(desc.id),
      })),
      challenge: decodeBase64Url(publicKey.challenge),
    },
  })) as PublicKeyCredential | null;

  if (!credential) {
    throw new DOMException("Passkey sign-in was cancelled.", "NotAllowedError");
  }
  const response = credential.response as AuthenticatorAssertionResponse;

  return {
    authenticatorAttachment: credential.authenticatorAttachment ?? undefined,
    clientExtensionResults: credential.getClientExtensionResults?.() ?? {},
    id: credential.id,
    rawId: encodeBase64Url(credential.rawId),
    response: {
      authenticatorData: encodeBase64Url(response.authenticatorData),
      clientDataJSON: encodeBase64Url(response.clientDataJSON),
      signature: encodeBase64Url(response.signature),
      ...(response.userHandle ? { userHandle: encodeBase64Url(response.userHandle) } : {}),
    },
    type: credential.type,
  };
}
