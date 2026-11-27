# Contributing

Agentfold is an Android client and a Go bridge for the Cursor CLI ACP protocol. It is not a Cursor product.

## Layout

- `apps/android` — Jetpack Compose app, package `dev.agentfold.app`
- `bridge` — `agentfoldd`
- `docs` — install, security, and release notes
- `docs/superpowers` — original design notes, kept for history

## Checks

```bash
cd bridge && go test ./...
cd apps/android && ./gradlew :app:assembleDebug
```

Do not commit tokens, session transcripts, APKs, or the built `agentfoldd` binary. `.gitignore` covers the usual paths. Screenshots belong in `docs/screenshots/` and only from mock mode.

## Behavior that is easy to break

- Localhost requests skip the bearer token. Non-localhost requests do not. Shells stay on localhost.
- The app probes port 8788, then 8787. The bridge default is `127.0.0.1:8787`.
- Do not send a CLI model slug such as `grok-4.7-high-fast` straight to `session/set_model`. The bridge splits that slug.
- Diff counts are the changed lines, not the size of the file.
- Subagent rows come from Cursor chats marked `isSubagent` on disk. Do not import chats that have no working directory just to fill the list.
- Force-stop the app after installing over a running copy.

## Name

Keep the launcher label Agentfold. You can say the app speaks to the Cursor CLI. Do not brand the app as Cursor.
