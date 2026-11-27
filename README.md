# Agentfold

Android client for a [Cursor CLI](https://cursor.com/docs/cli/acp) agent running on a machine you control. Not affiliated with Anysphere or Cursor.

The phone app talks to `agentfoldd` on localhost. The bridge supervises `agent acp`. Sign-in stays on that machine (`agent login`). The app does not store Cursor web cookies, and it does not include the Cursor CLI or Termux.

```
Android app  →  agentfoldd (127.0.0.1:8787)  →  agent acp
             →  SSH forward to a remote agentfoldd
```

The app also probes port 8788, for phones where 8787 is already taken.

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
