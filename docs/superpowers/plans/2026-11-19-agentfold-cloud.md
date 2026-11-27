# Agentfold Phase 2 — Cloud Agents Adapter

> Not in the public tree. Local and SSH only. This file is a later plan, not a claim that Cloud Agents work.

> Separate plan after v1 local/SSH Core + Review ships.

**Goal:** Add a Cloud Agents backend that reuses the same Inbox/Chat/Review UI as local ACP.

**Architecture:** Introduce/complete `SessionBackend` with `CloudAgentsBackend` alongside `BridgeClient` (`LocalAcpBackend`). UI selects backend per host kind: `local` | `ssh` | `cloud`.

## Constraints

- Prefer documented Cursor public/cloud surfaces and official mobile parity docs
- Do **not** reverse-engineer private APIs as the primary OSS path
- Fallback: Custom Tab / WebView to `cursor.com/agents` with deep links back into Inbox metadata only
- Same auth boundary: user signs in via official flows; app stores only tokens Cursor documents for third parties (if any)
- Trademark: never brand the cloud feature as an official Cursor Android app

## Acceptance (draft)

1. User can add a “Cloud” host and see cloud sessions in Inbox (or linked placeholders).
2. Starting a cloud task either drives a documented API **or** opens the official agents surface and records a local stub session for tracking.
3. Permissions/diffs that are unavailable on cloud are hidden, not fake-filled.
4. Local/SSH backends remain default and fully functional offline from cloud.

## Tasks (when started)

1. Spec amendment: cloud session field mapping vs ACP events
2. OAuth / login UX research against current Cursor docs
3. Implement `CloudAgentsBackend` stub → real adapter
4. Hosts UI: cloud profile
5. Feature flags + privacy mode warnings
6. Manual test matrix vs Cursor iOS feature list

## Non-goals

- Full PR merge admin if APIs are private-only
- Claiming App Store / Play “official Cursor” status
