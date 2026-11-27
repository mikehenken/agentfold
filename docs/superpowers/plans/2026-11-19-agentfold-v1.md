# Agentfold v1 Implementation Plan

> Historical plan. The product has moved past these checkboxes. Current behavior is the README and `docs/`. Do not treat an open box here as unfinished work.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship an on-device-buildable Android ACP client + `agentfoldd` bridge with Core + Review UX.

**Architecture:** Compose app talks to `agentfoldd` over localhost Bearer token (or SSH tunnel); bridge supervises `agent acp` and persists sessions.

**Tech Stack:** Kotlin 2.1 / Compose BOM 2025.05 / AGP 8.10.1; Go 1.22+ for bridge; Cursor CLI `agent acp`.

## Global Constraints

- Build on Termux with JDK 21, Gradle wrapper 8.13, aapt2 override, `--no-daemon`, `-Xmx1536m`
- Package id: `dev.agentfold.app`; no Cursor trademark in launcher name
- TDD for bridge protocol and domain models
- Design tokens from `design-system/agentfold/MASTER.md`
- Spec: `docs/superpowers/specs/2026-11-19-agentfold-design.md`
- No secrets in git

## File map

```
agentfold/
  bridge/
    go.mod
    main.go              # CLI serve
    acp.go               # JSON-RPC framing
    acp_test.go
    session.go           # session store
    session_test.go
    server.go            # HTTP /v1 API + SSE
    server_test.go
    permission.go
  apps/android/
    settings.gradle.kts
    build.gradle.kts
    gradle.properties
    local.properties
    app/build.gradle.kts
    app/src/main/AndroidManifest.xml
    app/src/main/java/dev/agentfold/app/
      MainActivity.kt
      ui/theme/Theme.kt
      ui/theme/Type.kt
      ui/Nav.kt
      ui/screens/*.kt
      data/BridgeClient.kt
      data/Models.kt
      data/HostStore.kt
      service/AgentfoldService.kt
```

---

### Task 1: Bridge ACP framing (TDD)

**Files:**
- Create: `bridge/acp.go`, `bridge/acp_test.go`, `bridge/go.mod`

**Produces:** `AcpClient` encode/decode newline JSON-RPC; map permission outcomes

- [ ] Write failing tests for request id increment, parse `session/update`, permission response shape
- [ ] Implement minimal framing
- [ ] `go test ./...` pass

### Task 2: Bridge session store + HTTP API (TDD)

**Files:**
- Create: `bridge/session.go`, `bridge/session_test.go`, `bridge/server.go`, `bridge/server_test.go`, `bridge/main.go`, `bridge/permission.go`

**Produces:** In-memory sessions; `/v1/health`, `/v1/sessions`, prompt, permission, events SSE stub

- [ ] Failing tests for create session + list + permission record
- [ ] Implement store + server with bearer auth
- [ ] Mock agent path: echo backend when `AGENTFOLD_MOCK=1` (no real `agent` required for CI)

### Task 3: Android shell + theme

**Files:**
- Create: `apps/android/**` Gradle project, `Theme.kt`, `Type.kt`, `MainActivity.kt` empty shell

**Produces:** `assembleDebug` APK with hybrid theme tokens

- [ ] Scaffold Gradle like kit-app-spike
- [ ] Apply MASTER colors/typography
- [ ] Build debug on-device

### Task 4: BridgeClient + domain models

**Files:**
- Create: `Models.kt`, `BridgeClient.kt`, unit tests if JVM-friendly

**Produces:** Health, sessions list/create, SSE parse, permission post

### Task 5: Inbox + Hosts + Nav

**Files:**
- Create: `Nav.kt`, `InboxScreen.kt`, `HostsScreen.kt`, `HostStore.kt`

**Produces:** Fold-aware nav; local host default `127.0.0.1:8787`; SSH profile CRUD (storage)

### Task 6: Chat + approvals + FGS

**Files:**
- Create: `ChatScreen.kt`, `PermissionSheet.kt`, `AgentfoldService.kt`

**Produces:** Streaming UI against mock/real bridge; notifications; foreground service

### Task 7: Review + annotate

**Files:**
- Create: `ReviewScreen.kt`, `DiffView.kt`, `AnnotateScreen.kt`

**Produces:** Diff list from `/diff` + git status; image annotate → prompt attachment metadata

### Task 8: OSS polish

**Files:**
- Create: `README.md`, `LICENSE`, Settings licenses screen polish

**Produces:** Build/run docs, Apache-2.0, rename checklist in README

### Task 9: Cloud Phase 2 plan only

**Files:**
- Create: `docs/superpowers/plans/2026-11-19-agentfold-cloud.md`

**Produces:** Separate plan; stub `SessionBackend` interface in app if not already present
