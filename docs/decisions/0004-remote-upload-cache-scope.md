# 0004 — Remote upload ids are cached per tenant: protocol + endpoint + credential fingerprint

Status: accepted (2026-12-19)

## Problem

Native upload transports (ADR 0003) hand back a provider-side media id — MiniMax
`mm_file://<file_id>`, an uploaded file id, an `asset://` id. Those ids belong to
the **account** behind the credential: they cannot be shared across accounts, and
they expire on the provider's schedule (MiniMax: 7 days). Uploading the same local
asset on every generation wastes quota and time.

The isolation key is not obvious:

- the **provider entry name** is just a label — it can be renamed, duplicated, or
  re-pointed to another account, so it is not an identity;
- the **API key** cannot be used raw (it is a secret) and is not a stable account id
  either — a key can be rotated (same account, new key) or swapped for another
  account's key, and we cannot tell which from the key alone.

## Decision

Scope = **protocol + endpoint (base URL) + credential fingerprint**, where the
fingerprint is `HMAC-SHA256(salt, apiKey ‖ 0 ‖ secretKey)` truncated, with a random
per-home salt in `$VIVAT_HOME/remote-salt` (0600). The cache lives in
`$VIVAT_HOME/remote/<scope-id>.json` as `sha256(content) → {remoteId, uploadedAt,
expiresAt}`.

- Same credential, same protocol endpoint → same scope → an uploaded id is reused.
- Key rotated or swapped to another account → different fingerprint → different
  scope → the asset is uploaded again; an id issued to the old credential is never
  sent under the new one.
- Two provider entries sharing the same credentials share the cache; renaming a
  provider does not orphan it; a provider pointed at a gateway (different base URL)
  has its own scope.
- Expiry comes from the protocol declaration (`ManifestUpload.ttl`: MiniMax
  `video_generation_input` = 7 days). Missing/expired entries are uploaded again.
- The cache is disposable: deleting `$VIVAT_HOME/remote/` costs one upload per
  asset. Any failure to open or write it degrades to a plain upload.

## Trade-offs

- Rotating a key re-uploads once per asset (conservative — correct for both "same
  account, new key" and "new account").
- The same account accessed with two different keys keeps two scopes (duplicate
  uploads) — accepted: indistinguishable from two accounts without an account
  identity from the provider.
- A key replaced by a *different key of the same account* still re-uploads; if a
  provider exposes a stable account id and the user wants sharing across keys, a
  future provider-level `accountId` hint could replace the fingerprint.
