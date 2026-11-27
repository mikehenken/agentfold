# Security model

Agentfold is a remote control for a coding agent. The agent can read and edit files and run commands. Treat the bridge like a shell.

## What the app stores

- Host address, SSH fields, and the bridge bearer token, in encrypted preferences when the device allows it. If that fails, they fall back to app-private storage.
- It does not store Cursor web cookies. `agent login` stays on the host.
- Session transcripts live on the host, under `~/.config/agentfold/sessions` and the Cursor chat store. Those files are private. Do not commit them.

## What the bridge trusts

- A request with a browser `Origin` header is refused. The API is not for web pages.
- A request from a non-loopback address must send `Authorization: Bearer` with the token from `~/.config/agentfold/token`.
- A request from `127.0.0.1` or `::1` is accepted without the token. Any other app on that machine can call the bridge. On a phone, that includes every app that can open localhost. This is deliberate so the app works before the token is pasted. It means a malicious local app can start agents and read files the bridge can read.
- Shells (`/v1/shells`) are rejected unless the caller is on loopback.
- File browse and file read stay under the host home directory, `/home`, and the Termux home. Symlinks that leave those roots are rejected. Dotfiles are hidden from the listing. The file preview cap is 200 KB. This is not a sandbox against the agent itself: `agent acp` runs as the host user.
- The default listen address is loopback. `agentfoldd` refuses `0.0.0.0` and other public addresses unless you pass `-allow-remote`.
- The token file is created mode `0600`. The process log prints the path only.

## What to do before you publish a fork

- Do not commit `~/.config/agentfold/`, screenshots of real chats, or `adb` logs. Chats contain source code and sometimes account text.
- Do not bind `-allow-remote` on a shared network.
- Keep approval on **Ask** for folders you do not already trust. **Run** auto-approves tools. **Auto** adds `--auto-review` the next time the agent process starts.
- Settings reads `agentLoggedIn` and `agentLoginKnown` from a cached `agent status` check. If that command does not answer, the login state stays unknown and Settings does not say the agent is signed out. The status text itself is not returned on the health route. Practice mode reports signed out, and known.

## Reporting a problem

Open a private security report rather than a public issue if the bug lets someone off the machine reach the bridge, steal the token, or escape the file-root check. Include the version and what you expected. Do not paste the token, `agent status` output, or a transcript.
