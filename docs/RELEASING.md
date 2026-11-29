# Public release checklist

Agentfold can be a public source repo. It is not ready for a store listing. [Play rejects the on-phone Termux stack](https://support.google.com/googleplay/android-developer/answer/16559646). Ship source, a debug APK, and docs. Let people run the bridge on hardware they already control.

## Release APK

Every version ships one signed release APK, `dist/agentfold-<versionName>.apk`. Debug APKs stay for local installs. A release APK is signed with a different key, so it does not install over the debug app already on a phone. Uninstall first, or keep using debug until you switch.

The signing key lives outside the repo, in `~/.config/agentfold/keystore.properties` and `release.keystore`. The same key signs every version. A new key means Android will not upgrade the previous APK.

```bash
cd apps/android
./gradlew :app:releaseApk
```

Tag `v0.1.1` (matching `versionName`) and the release workflow builds that APK and attaches it to the GitHub release. `v0.1.0` stays on the old commit. The workflow needs four secrets, all from that same keystore: `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`. It refuses to publish an unsigned file. The next tag also publishes `dist/SHA256SUMS`. Bump `versionCode` by 1 for every APK you ship. Bump `versionName` when the public version changes.

The published `v0.1.0` file `agentfold-0.1.0.apk` hashes to `1d25918be237815f0321fb8569bc3eb6d93496ebc7aa46dd9247fffd7e45afac`.

## Do this before the first public push

- Confirm `git status` has no `token`, session JSON, APK, `bridge/agentfoldd`, `local.properties`, or screenshots of a real chat.
- Keep the product name Agentfold. Do not use the Cursor name or icon as the product. The in-app line is "Not affiliated with Cursor."
- License is Apache-2.0. Third-party Android libraries stay as Gradle dependencies. Do not vendor the Cursor CLI.
- `go test ./...` in `bridge/` passes. `./gradlew :app:assembleDebug` passes.
- README install steps match the binary you actually run.

## Issues people will hit

- **Bridge did not come up.** Termux is missing, `allow-external-apps` is off, or `scripts/install-host.sh` was never run in the Ubuntu guest. The first proot start can take half a minute. The app probes 8788 and then 8787.
- **Chat fails at once.** `agent login` was never run on the host, or `agent` is not on the bridge's `PATH`.
- **Could not set model.** The CLI's printed slug is not always a legal ACP model id. The bridge splits the slug into a base model plus effort and fast. An agent process that started before that fix keeps the old error until it restarts. Old notes stay in the transcript.
- **Terminal shows HTTP 404.** Shells live in the bridge's memory. After a restart the old tab id is gone. Open a new terminal.
- **Diff counts look huge.** Edits saved before the line-diff fix stored added and removed for the whole file. New edits count the changed lines. This folder may not be a git repo, so old cards cannot be repaired.
- **No subagents in this chat.** The sidebar lists only subagent chats Cursor saved on disk. A parent with none shows none.
- **Force-stop after install.** Android keeps the old process, so the new APK looks like it did nothing.

## Onboarding

When the bridge is down, the chat list and Settings show the setup steps: Termux from F-Droid, `allow-external-apps`, and `agent login`. A token is only required for a bridge on another machine. The longer version is in [INSTALL.md](INSTALL.md). `scripts/check-host.sh` prints what is missing without printing the token or the account line.

## Install and management

Do not bundle Termux or `agent` inside the APK. Termux's current builds are not allowed to ship the way Play wants, and the Cursor CLI is proprietary. Bundling either one is how a store submission gets rejected and how the license story breaks.

What we can ship:

- this source repo
- `scripts/agentfoldd-supervise.sh`, which loops the bridge on localhost
- a debug APK from CI, labeled debug, for people who already have a bridge
- later, an F-Droid recipe that builds the APK only

`scripts/install-host.sh` builds `agentfoldd` and runs `scripts/check-host.sh`. Neither prints the token. If the bridge does not come up, the app says whether Termux itself is missing.

`install-host.sh` builds with `CGO_ENABLED=0`. That binary is static, so the bridge itself runs in Termux without the Ubuntu guest. The Cursor CLI may still need that guest.

## Cross-device

- `minSdk` is 26. `targetSdk` is 36. The UI is Compose and already uses a collapsible sidebar on wide screens (the Fold inner display). Cover screens and phones get a drawer. That needs a pass on a small phone, a tablet, and an emulator, not only the Fold.
- The bridge is Linux, not the APK. An x86_64 emulator can install the app and still have nothing to talk to unless the bridge runs on a computer and the host URL points at an SSH forward.
- `agent` must match the guest CPU. An arm64 phone and an x86_64 desktop are different downloads.
- CI builds the APK and installs it on an API 36 emulator (`pixel_fold` and `pixel_tablet`). It does not boot the bridge or the Cursor CLI. A green workflow does not mean a chat works.

## Screenshots

The pictures sit next to the feature they show in the [README](../README.md) and in the [install guide](INSTALL.md). The files are listed in [docs/screenshots](screenshots/). They are Fold captures of one practice session titled "Release notes". Do not replace them with a photograph of a real chat.

## Docs to keep public

- [README](../README.md), [INSTALL](INSTALL.md), [SECURITY](SECURITY.md), [CONTRIBUTING](../CONTRIBUTING.md)
- Design notes under `docs/superpowers/` are history. The README wins when they disagree.
- `design-system/agentfold/MASTER.md` is the color and type source. The running theme is the near-black palette in the app.

## Features people will ask for

Already in this version:

- export, archive, or delete a session from the session menu
- add an SSH host from Settings
- a signed APK on each version tag. `v0.1.1` is the current one

Still missing:

- a `SHA256SUMS` file on the old `v0.1.0` release. Its hash is written above. `v0.1.1` attaches that file from the workflow.

Later, not blockers for a public repo:

- F-Droid
- Cloud Agents
- more than the local and SSH hosts
- iOS

## Security pass before strangers clone it

Read [SECURITY.md](SECURITY.md). The open items are:

- localhost callers skip the bearer token
- file access is the host user's home, which is what a coding agent needs and more than a store sandbox would allow

Health no longer pretends the agent is signed in. When `agent status` does not answer, Settings leaves the login line off. Do not "fix" the localhost trust by hiding it. Keep the listen address on loopback.
