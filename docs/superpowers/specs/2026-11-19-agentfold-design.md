# Agentfold Design Spec

> Historical design note from 2026-11-19. Install, security, and release status live in the README and `docs/`. The bridge default port is 8787. The phone app also probes 8788.

**Date:** 2026-11-19  
**Status:** Approved for v1 implementation (plan execute)  
**Working name:** Agentfold (rename before public launch; do not use “Cursor” as the product name)

## 1. Goal

An open-source Android app that directs Cursor CLI agents (`agent acp`) from a phone—local on-device first, SSH remotes next—with Core + Review UX comparable to Cursor for iOS control surfaces, Claude-like conversation feel, and OLED agent chrome. Cloud Agents are Phase 2 behind the same session model.

## 2. Actors

| Actor | Role |
|-------|------|
| Developer (primary) | Starts/steers agents, approves tools, reviews diffs on phone |
| Host machine | Runs `agentfoldd` + `agent acp` (Fold 7 Ubuntu guest or SSH remote) |
| Cursor account | Authenticated on the host via `agent login` / API key—not in the app |

## 3. Architecture

```
Compose App ──► Connection manager ──► agentfoldd (local :8787)
                                   └─► agentfoldd (SSH tunnel)
                                            │
                                            ▼
                                       agent acp (stdio JSON-RPC)
```

- **App:** Kotlin + Jetpack Compose; built on-device (Termux toolchain).
- **Bridge (`agentfoldd`):** Go daemon; spawns/supervises `agent acp`; multiplexes sessions; persists transcripts for resume; emits events for push (done, needs permission, needs input).
- **Local trust:** `127.0.0.1` + bearer token file (kit-like). Refuse requests with browser `Origin` headers.
- **Auth:** Host-side only. App never stores Cursor web cookies.
- **Phase 2:** Cloud Agents adapter implements the same session/event interface; prefer documented APIs; PWA/deep-link fallback if needed.

## 4. v1 Scope (Core + Review)

### In

- Hosts: local Fold7 bridge + SSH profiles (Keystore / EncryptedSharedPreferences)
- Inbox (cache-first): Running / Needs you / Ready to review / Done
- Chat: streaming tokens, modes (agent / plan / ask), tool cards, stop
- ACP extensions: `cursor/ask_question`, `cursor/create_plan`, todos/tasks display
- Permissions: allow-once / allow-always / reject-once via sheet + notification
- Session resume after app kill (bridge retains state)
- Push / FGS: turn complete, needs input, permission
- Review: file list, unified diff, git status
- Image attach + annotate → follow-up context
- Fold layouts: cover bottom nav ≤4; unfolded rail; Chat|Review split when wide

### Out (v1)

- Full IDE / file browser / terminal
- Hatch console features
- PR merge via undocumented Cursor private APIs
- iOS Live Activities / Dynamic Island parity
- Cloud Agents (Phase 2)

## 5. Screen map

| Screen | Purpose |
|--------|---------|
| Inbox | Session list across hosts; New agent |
| Chat | Streaming conversation + composer |
| Review | Diffs, git status, annotate → follow-up |
| Hosts | Local + SSH profiles, health |
| Settings | Theme, notifications, licenses, bridge help |

**Nav:** ≤600dp → bottom bar (Inbox, Hosts, Review, Settings). ≥600dp → OLED left rail + main pane.

## 6. ACP coverage

| Method | Client behavior |
|--------|-----------------|
| `initialize` / `authenticate` | Bridge on connect (`cursor_login`) |
| `session/new` / `session/load` | New agent / resume |
| `session/prompt` | User message (+ image parts when supported) |
| `session/update` | Stream UI (message chunks, tool calls) |
| `session/request_permission` | Sheet + notification |
| `session/cancel` | Stop |
| `cursor/ask_question` | Blocking multiple-choice sheet |
| `cursor/create_plan` | Plan approval sheet |
| `cursor/update_todos` | Todo panel |
| `cursor/task` | Subagent card |
| `cursor/generate_image` | Image card when path/data present |

Modes: `agent`, `plan`, `ask`.

## 7. Bridge HTTP API (v1)

Base: `http://127.0.0.1:8787` (local) or tunneled equivalent.

| Endpoint | Behavior |
|----------|----------|
| `GET /v1/health` | `{ ok, agentLoggedIn, version }` |
| `GET /v1/sessions` | Inbox list |
| `POST /v1/sessions` | `{ cwd, mode }` → create |
| `GET /v1/sessions/{id}` | Session detail + transcript |
| `POST /v1/sessions/{id}/prompt` | `{ text, attachments? }` |
| `POST /v1/sessions/{id}/cancel` | Cancel |
| `POST /v1/sessions/{id}/permission` | `{ requestId, outcome }` |
| `GET /v1/sessions/{id}/events` | SSE stream of updates |
| `GET /v1/sessions/{id}/diff` | Changed files + patches |
| `GET /v1/sessions/{id}/git` | Status summary |

Auth: `Authorization: Bearer <token>`.

## 8. Acceptance examples

### A. Local stream

**Given** `agentfoldd` is running on the phone and `agent` is logged in  
**When** the user creates a session on Local and sends “Reply with exactly: OK-AF”  
**Then** the chat streams the reply and the session moves to Done (or Ready to review)

### B. SSH session

**Given** an SSH host profile with working bridge  
**When** the user starts a session on that host  
**Then** streaming and permissions work the same as local

### C. Permission

**Given** an agent requests tool permission  
**When** the user taps Allow once on the notification or sheet  
**Then** the bridge returns `allow-once` and the tool proceeds

### D. Resume

**Given** an active session  
**When** the user force-stops the app and reopens  
**Then** Inbox shows the session and Chat restores transcript from the bridge

### E. Diff follow-up

**Given** the agent changed files  
**When** the user opens Review, selects a hunk, and sends a follow-up  
**Then** the prompt includes that file/hunk context

### F. Image annotate

**Given** the user attaches a screenshot and draws/marks a region  
**When** they send  
**Then** the prompt includes the image (and annotation metadata when available)

## 9. Error handling

- Bridge down → Inbox banner + Hosts “Start bridge” / reconnect
- Agent not logged in → Hosts shows action: run `agent login` on host
- SSH failure → clear error on profile; no silent retry storms (backoff)
- Permission timeout (2 min) → treat as reject-once; notify user
- Malformed ACP → log; surface “Agent protocol error” without crashing UI

## 10. Security

- Token never logged; mode 600 on disk
- SSH credentials only in Android Keystore / EncryptedSharedPreferences
- No secrets in git
- Local server binds loopback only
- Trademark: product name ≠ Cursor; docs say “compatible with Cursor CLI / ACP”

## 11. License & OSS

- Default: **Apache-2.0** (compatible with many Go/Android deps)
- README: build on-device, install bridge, `agent login`, screenshots policy
- Rename checkpoint before any store listing

## 12. Phase 2 boundary (Cloud)

Separate plan: Cloud Agents adapter sharing session/event types. Non-goal for v1 code paths except a stub interface `SessionBackend` with `LocalAcpBackend` implemented.

## 13. Design system

See [design-system/agentfold/MASTER.md](../../../design-system/agentfold/MASTER.md). UI release gate: ui-ux-pro-max pre-delivery checklist.

## 14. Testing

- Bridge: Go unit tests for JSON-RPC framing, permission mapping, session store
- App: ViewModel/domain unit tests where practical; on-device manual for Compose streaming/Fold
- TDD for bridge protocol and domain models before production code
