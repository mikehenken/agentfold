# Public release checklist

Agentfold can be a public source repo. It is not ready for a store listing. [Play rejects the on-phone Termux stack](https://support.google.com/googleplay/android-developer/answer/16559646). Ship source, a debug APK, and docs. Let people run the bridge on hardware they already control.

## Release APK

Every version ships one signed release APK, `dist/agentfold-<versionName>.apk`. Debug APKs stay for local installs. A release APK is signed with a different key, so it does not install over the debug app already on a phone. Uninstall first, or keep using debug until you switch.

The signing key lives outside the repo, in `~/.config/agentfold/keystore.properties` and `release.keystore`. The same key signs every version. A new key means Android will not upgrade the previous APK.

```bash
cd apps/android
./gradlew :app:releaseApk
```

Tag `v0.1.0` (matching `versionName`) and the release workflow builds that APK and attaches it to the GitHub release. The workflow needs four secrets, all from that same keystore: `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`. It refuses to publish an unsigned file. Bump `versionCode` by 1 for every APK you ship. Bump `versionName` when the public version changes.

## Do this before the first public push

- Confirm `git status` has no `token`, session JSON, APK, `bridge/agentfoldd`, `local.properties`, or screenshots of a real chat.
- Keep the product name Agentfold. Do not use the Cursor name or icon as the product. The in-app line is "Not affiliated with Cursor."
- License is Apache-2.0. Third-party Android libraries stay as Gradle dependencies. Do not vendor the Cursor CLI.
- `go test ./...` in `bridge/` passes. `./gradlew :app:assembleDebug` passes.
- README install steps match the binary you actually run.

## Issues people will hit

- **Bridge did not start.** Termux is missing, `allow-external-apps` is off, the starter script was wiped, or port 8787 is taken. The app probes 8788 and then 8787.
- **Chat fails at once.** `agent login` was never run on the host, or `agent` is not on the bridge's `PATH`.
- **Could not set model.** The CLI's printed slug is not always a legal ACP model id. The bridge splits the slug into a base model plus effort and fast. An agent process that started before that fix keeps the old error until it restarts. Old notes stay in the transcript.
- **Terminal shows HTTP 404.** Shells live in the bridge's memory. After a restart the old tab id is gone. Open a new terminal.
- **Diff counts look huge.** Edits saved before the line-diff fix stored added and removed for the whole file. New edits count the changed lines. This folder may not be a git repo, so old cards cannot be repaired.
- **No subagents in this chat.** The sidebar lists only subagent chats Cursor saved on disk. A parent with none shows none.
- **Force-stop after install.** Android keeps the old process, so the new APK looks like it did nothing.

## Onboarding still missing in the app

Settings can start the bridge and reconnect. It does not yet explain, on a fresh phone:

- install Termux from F-Droid, not Play
- enable `allow-external-apps`
- run `agent login`
- why a token is optional on localhost and required over SSH

Those steps are in [INSTALL.md](INSTALL.md). The app should grow a first-run sheet that says the same thing before a store build.

## Install and management

Do not bundle Termux or `agent` inside the APK. Termux's current builds are not allowed to ship the way Play wants, and the Cursor CLI is proprietary. Bundling either one is how a store submission gets rejected and how the license story breaks.

What we can ship:

- this source repo
- `scripts/agentfoldd-supervise.sh`, which loops the bridge on localhost
- a debug APK from CI, labeled debug, for people who already have a bridge
- later, an F-Droid recipe that builds the APK only

What we should make easier next:

- one host script that builds `agentfoldd`, checks `agent` is logged in, and prints the listen address without printing the token
- an in-app host test that distinguishes "port closed", "Termux missing", and "agent not logged in"
- a bionic build of `agentfoldd` so proot is optional. The Cursor CLI may still need a glibc guest.

## Cross-device

- `minSdk` is 26. `targetSdk` is 36. The UI is Compose and already uses a collapsible sidebar on wide screens (the Fold inner display). Cover screens and phones get a drawer. That needs a pass on a small phone, a tablet, and an emulator, not only the Fold.
- The bridge is Linux, not the APK. An x86_64 emulator can install the app and still have nothing to talk to unless the bridge runs on a computer and the host URL points at an SSH forward.
- `agent` must match the guest CPU. An arm64 phone and an x86_64 desktop are different downloads.
- CI builds the APK and installs it on an API 36 emulator (`pixel_fold` and `pixel_tablet`). It does not boot the bridge or the Cursor CLI. A green workflow does not mean a chat works.

## Screenshots

Take every shot in mock mode against one fixture, then commit those PNGs under `docs/screenshots/`. Do not photograph a real session. Transcripts contain private code.

Fixture: `-mock`, one session titled "Release notes", one edited file `notes.md` with a known two-line change, one terminal tab, one subagent row, Files and Changes both open. Same window size for the set (phone width and a 600dp-wide fold). Shoot:

- chat with a tool card
- permission card
- Changes
- Files, including markdown preview
- terminal
- sidebar with a subagent
- Settings, connected, practice mode
- first-run, bridge down

The shots are not in the tree yet.

## Docs to keep public

- [README](../README.md), [INSTALL](INSTALL.md), [SECURITY](SECURITY.md), [CONTRIBUTING](../CONTRIBUTING.md)
- Design notes under `docs/superpowers/` are history. The README wins when they disagree.
- `design-system/agentfold/MASTER.md` is the color and type source. The running theme is the near-black palette in the app.

## Features people will ask for

Before calling it a release other people depend on:

- first-run sheet described above
- a real `agentLoggedIn` check
- export or delete a session from the UI
- SSH host setup that does not require reading the source
- a signed build and a checksum

Later, not blockers for a public repo:

- F-Droid
- Cloud Agents
- more than the local and SSH hosts
- iOS

## Security pass before strangers clone it

Read [SECURITY.md](SECURITY.md). The open items are:

- localhost callers skip the bearer token
- health always claims the agent is signed in
- file access is the host user's home, which is what a coding agent needs and more than a store sandbox would allow

Do not "fix" those by hiding them. Document them, and keep the listen address on loopback.
