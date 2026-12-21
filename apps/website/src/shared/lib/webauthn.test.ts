/* @vitest-environment jsdom */

import { describe, expect, it, vi } from "vite-plus/test";

import {
  createPasskeyCredential,
  decodeBase64Url,
  encodeBase64Url,
  getPasskeyAssertion,
  isWebAuthnCancelledError,
} from "./webauthn.ts";

describe("webauthn helpers", () => {
  it("round-trips base64url encoding and decoding", () => {
    const bytes = new Uint8Array([0, 1, 2, 251, 252, 253, 254, 255]);
    const encoded = encodeBase64Url(bytes);
    expect(encoded).not.toContain("+");
    expect(encoded).not.toContain("/");
    expect(encoded).not.toContain("=");
    expect(Array.from(decodeBase64Url(encoded))).toEqual(Array.from(bytes));
  });

  it("detects WebAuthn cancellation errors", () => {
    expect(isWebAuthnCancelledError(new DOMException("cancelled", "NotAllowedError"))).toBe(true);
    expect(isWebAuthnCancelledError(new DOMException("aborted", "AbortError"))).toBe(true);
    expect(isWebAuthnCancelledError(new Error("network error"))).toBe(false);
  });

  it("serializes created credentials into W3C JSON shape", async () => {
    const rawId = new Uint8Array([10, 20, 30]).buffer;
    const clientDataJSON = new Uint8Array([1, 2, 3]).buffer;
    const attestationObject = new Uint8Array([4, 5, 6]).buffer;

    const createMock = vi.fn().mockResolvedValue({
      authenticatorAttachment: "platform",
      getClientExtensionResults: () => ({}),
      id: "ChQe",
      rawId,
      response: {
        attestationObject,
        clientDataJSON,
        getTransports: () => ["internal", "hybrid"],
      },
      type: "public-key",
    });

    Object.defineProperty(navigator, "credentials", {
      configurable: true,
      value: { create: createMock, get: vi.fn() },
    });

    const result = await createPasskeyCredential({
      publicKey: {
        challenge: encodeBase64Url(new Uint8Array([7, 8, 9])),
        pubKeyCredParams: [{ alg: -7, type: "public-key" }],
        rp: { id: "localhost", name: "OpenTickly" },
        user: {
          displayName: "Owner",
          id: encodeBase64Url(new Uint8Array([0, 0, 0, 0, 0, 0, 0, 1])),
          name: "owner@example.com",
        },
      },
    });

    expect(createMock).toHaveBeenCalledTimes(1);
    expect(result).toMatchObject({
      authenticatorAttachment: "platform",
      id: "ChQe",
      rawId: encodeBase64Url(rawId),
      response: {
        attestationObject: encodeBase64Url(attestationObject),
        clientDataJSON: encodeBase64Url(clientDataJSON),
        transports: ["internal", "hybrid"],
      },
      type: "public-key",
    });
  });

  it("serializes assertion responses into W3C JSON shape", async () => {
    const rawId = new Uint8Array([10, 20, 30]).buffer;
    const clientDataJSON = new Uint8Array([1, 2, 3]).buffer;
    const authenticatorData = new Uint8Array([4, 5, 6]).buffer;
    const signature = new Uint8Array([7, 8, 9]).buffer;
    const userHandle = new Uint8Array([0, 0, 0, 0, 0, 0, 0, 1]).buffer;

    const getMock = vi.fn().mockResolvedValue({
      authenticatorAttachment: "platform",
      getClientExtensionResults: () => ({}),
      id: "ChQe",
      rawId,
      response: {
        authenticatorData,
        clientDataJSON,
        signature,
        userHandle,
      },
      type: "public-key",
    });

    Object.defineProperty(navigator, "credentials", {
      configurable: true,
      value: { create: vi.fn(), get: getMock },
    });

    const result = await getPasskeyAssertion({
      publicKey: {
        challenge: encodeBase64Url(new Uint8Array([9, 8, 7])),
        rpId: "localhost",
      },
    });

    expect(getMock).toHaveBeenCalledTimes(1);
    expect(result).toMatchObject({
      id: "ChQe",
      rawId: encodeBase64Url(rawId),
      response: {
        authenticatorData: encodeBase64Url(authenticatorData),
        clientDataJSON: encodeBase64Url(clientDataJSON),
        signature: encodeBase64Url(signature),
        userHandle: encodeBase64Url(userHandle),
      },
      type: "public-key",
    });
  });
});
