# Agentfold

Android client for a [Cursor CLI](https://cursor.com/docs/cli/acp) agent running on a machine you control. Not affiliated with Anysphere or Cursor.

The phone app talks to `agentfoldd` on localhost. The bridge supervises `agent acp`. Sign-in stays on that machine (`agent login`). The app does not store Cursor web cookies, and it does not include the Cursor CLI or Termux.

```
Android app  →  agentfoldd (127.0.0.1:8787)  →  agent acp
             →  SSH forward to a remote agentfoldd
```

The app also probes port 8788, for phones where 8787 is already taken.

The shots below are the public mock fixture: one chat titled “Release notes”, a two-line edit to `notes.md`, a permission prompt, files, a terminal, and a subagent. They are not a personal session.

<p>
  <img src="docs/screenshots/fold.png" alt="Chat beside the Files changed panel" width="720">
</p>

| Chat | Files changed | Sidebar |
| --- | --- | --- |
| <img src="docs/screenshots/chat.png" alt="Chat with a file edit" width="220"> | <img src="docs/screenshots/changes.png" alt="Files changed panel" width="220"> | <img src="docs/screenshots/sidebar.png" alt="Chat list with a subagent" width="220"> |

| Permission | Files | Terminal |
| --- | --- | --- |
| <img src="docs/screenshots/permission.png" alt="Permission prompt" width="220"> | <img src="docs/screenshots/files.png" alt="Markdown preview" width="220"> | <img src="docs/screenshots/terminal.png" alt="In-session terminal" width="220"> |

| Settings | First run |
| --- | --- |
| <img src="docs/screenshots/settings.png" alt="Settings in practice mode" width="220"> | <img src="docs/screenshots/firstrun.png" alt="Bridge not running" width="220"> |

## Start here

- [Install](docs/INSTALL.md) — Termux phone, or a desktop bridge
- [Security](docs/SECURITY.md) — what the bridge can do, and what it trusts
- [Releasing](docs/RELEASING.md) — what is still in the way of a public build
- [Contributing](CONTRIBUTING.md)

```bash
cd bridge
go test ./...
go build -o agentfoldd .
./agentfoldd -mock     # practice, no Cursor account
./agentfoldd           # after `agent login`
```

The token file is `~/.config/agentfold/token`. The log prints that path, not the token. Loopback clients may omit it. Every other client sends `Authorization: Bearer`.

Package id: `dev.agentfold.app`. Launcher label: **Agentfold**. License: Apache-2.0, see [LICENSE](LICENSE).

## What works

Local and SSH hosts, streaming chat, Agent / Plan / Ask, Ask / Run / Auto approval, tool cards, diffs, git status, file browse with syntax highlighting and markdown preview, in-session terminals, subagent sessions Cursor has saved, session resume, and notifications. Cloud Agents are not in this tree.

## Older notes

The design writeups under `docs/superpowers/` and `design-system/agentfold/MASTER.md` are the original spec. This README and `docs/` are the current contract when they disagree.

Do not use the Cursor name or artwork as the product name or icon.
