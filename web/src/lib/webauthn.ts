// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Thin WebAuthn helpers: the server speaks JSON with base64url fields, the
 * browser API wants ArrayBuffers. Works in every browser with WebAuthn, not
 * only those that have PublicKeyCredential.parse*OptionsFromJSON.
 */

/** Whether this browser can create and use passkeys. */
export function webauthnSupported(): boolean {
  return (
    typeof globalThis.PublicKeyCredential !== 'undefined' &&
    typeof navigator !== 'undefined' &&
    typeof navigator.credentials !== 'undefined'
  )
}

/** The user dismissed or failed the browser's passkey prompt. */
export class PasskeyCancelled extends Error {
  constructor() {
    super('passkey prompt cancelled')
    this.name = 'PasskeyCancelled'
  }
}

export function fromBase64Url(value: string): ArrayBuffer {
  const padded = value.replaceAll('-', '+').replaceAll('_', '/')
  const binary = atob(padded + '='.repeat((4 - (padded.length % 4)) % 4))
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
  return bytes.buffer
}

export function toBase64Url(buffer: ArrayBuffer): string {
  let binary = ''
  for (const byte of new Uint8Array(buffer)) binary += String.fromCharCode(byte)
  return btoa(binary).replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '')
}

interface DescriptorJSON {
  id: string
  type: PublicKeyCredentialType
  transports?: AuthenticatorTransport[]
}

function descriptors(
  list: DescriptorJSON[] | undefined,
): PublicKeyCredentialDescriptor[] | undefined {
  return list?.map((d) => ({ ...d, id: fromBase64Url(d.id) }))
}

type Options = Record<string, unknown>

function publicKeyOf(options: Options): Record<string, unknown> {
  const pk = options.publicKey
  if (typeof pk !== 'object' || pk === null) throw new Error('malformed WebAuthn options')
  return pk as Record<string, unknown>
}

async function ceremony(run: () => Promise<Credential | null>): Promise<PublicKeyCredential> {
  let credential: Credential | null
  try {
    credential = await run()
  } catch (error) {
    // NotAllowedError: cancelled, timed out or no matching credential.
    if (error instanceof DOMException && ['NotAllowedError', 'AbortError'].includes(error.name)) {
      throw new PasskeyCancelled()
    }
    throw error
  }
  if (!(credential instanceof PublicKeyCredential)) throw new PasskeyCancelled()
  return credential
}

/** Runs navigator.credentials.create() for the server's options; returns the JSON to send back. */
export async function createPasskey(options: Options): Promise<Record<string, unknown>> {
  const pk = publicKeyOf(options) as unknown as {
    challenge: string
    user: { id: string }
    excludeCredentials?: DescriptorJSON[]
  }
  const credential = await ceremony(() =>
    navigator.credentials.create({
      publicKey: {
        ...(pk as object),
        challenge: fromBase64Url(pk.challenge),
        user: { ...pk.user, id: fromBase64Url(pk.user.id) },
        excludeCredentials: descriptors(pk.excludeCredentials),
      } as PublicKeyCredentialCreationOptions,
    }),
  )
  const response = credential.response as AuthenticatorAttestationResponse
  return {
    id: credential.id,
    rawId: toBase64Url(credential.rawId),
    type: credential.type,
    response: {
      clientDataJSON: toBase64Url(response.clientDataJSON),
      attestationObject: toBase64Url(response.attestationObject),
      transports: response.getTransports(),
    },
  }
}

/** Runs navigator.credentials.get() for the server's options; returns the JSON to send back. */
export async function getPasskey(options: Options): Promise<Record<string, unknown>> {
  const pk = publicKeyOf(options) as unknown as {
    challenge: string
    allowCredentials?: DescriptorJSON[]
  }
  const credential = await ceremony(() =>
    navigator.credentials.get({
      publicKey: {
        ...pk,
        challenge: fromBase64Url(pk.challenge),
        allowCredentials: descriptors(pk.allowCredentials),
      },
    }),
  )
  const response = credential.response as AuthenticatorAssertionResponse
  return {
    id: credential.id,
    rawId: toBase64Url(credential.rawId),
    type: credential.type,
    response: {
      clientDataJSON: toBase64Url(response.clientDataJSON),
      authenticatorData: toBase64Url(response.authenticatorData),
      signature: toBase64Url(response.signature),
      userHandle: response.userHandle ? toBase64Url(response.userHandle) : undefined,
    },
  }
}
