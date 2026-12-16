// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package sso signs people in with OpenID Connect (authorisation code flow
// with PKCE, state and nonce) and SAML 2.0 (SP-initiated Web Browser SSO)
// against identity providers that administrators configure at runtime. See
// docs/adr/0016-oidc-sso.md and docs/adr/0020-saml-sso.md.
//
// The flow:
//
//   - Start stores a pending login (hashed state, nonce, encrypted PKCE
//     verifier) and returns the provider's authorisation URL together with
//     the state, which the caller also puts in a short-lived HttpOnly cookie
//     that ties the login to the browser that began it.
//   - Callback consumes the pending login exactly once, exchanges the code,
//     verifies the ID token (signature, issuer, audience, expiry, nonce),
//     maps claims to a person (identities by provider and subject; existing
//     users are matched by email only when the provider asserts that the
//     address is verified; just-in-time provisioning is opt-in per provider),
//     synchronises roles from group mappings and asks internal/auth for the
//     session.
//
// Everything the identity provider sends is untrusted input: claims are
// size-limited, never logged and never stored beyond what mapping needs.
// Tokens, authorisation codes and client secrets never reach logs or audit
// events.
//
// SAML (saml*.go) shares identity linking, just-in-time provisioning, group
// to role synchronisation, the MFA interaction and the audit events with
// OpenID Connect (completeSignIn). Start sends an AuthnRequest by the
// HTTP-Redirect binding and stores its ID with a hashed RelayState; ACS
// consumes that state once and verifies the response with
// github.com/crewjam/saml against the certificates stored for the provider
// only: a signature by those certificates, issuer, audience, destination,
// recipient, validity, InResponseTo equal to the stored request ID, and an
// assertion ID that has not been seen before.
package sso
