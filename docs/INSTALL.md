# Install

Agentfold is an Android screen for a Cursor CLI agent running on a computer you control. The app does not contain the Cursor CLI, and it does not contain Termux.

You need three pieces:

1. The Android app `dev.agentfold.app`.
2. `agentfoldd`, the local bridge, on a machine where `agent` can run.
3. A Cursor CLI login on that machine (`agent login`). The app never sees that login.

## Phone with Termux

This is the setup used on a Galaxy Z Fold. It is optional. A desktop or a remote shell works too.

Termux on Google Play is years out of date and cannot run this stack. Install Termux from [F-Droid](https://f-droid.org/packages/com.termux/) or the Termux GitHub releases. In Termux:

```bash
pkg install proot-distro
proot-distro install ubuntu
```

Inside the Ubuntu guest, install Go and the [Cursor CLI](https://cursor.com/docs/cli/overview), then:

```bash
agent login
cd /path/to/agentfold
scripts/install-host.sh
```

`scripts/install-host.sh` runs the bridge tests and builds `agentfoldd` with cgo off, so the bridge binary is static and runs in Termux itself. `scripts/check-host.sh` then prints what is still missing. Neither script prints the token.

Copy `scripts/agentfoldd-supervise.sh` to a durable path and point a Termux command at it. The sample listens on `127.0.0.1:8787`. If that port is already taken, change the script and the in-app host to the same port. The app probes `8788`, then `8787`.

Termux must allow external apps to run commands (`allow-external-apps = true` in `~/.termux/termux.properties`), then restart Termux. The app sends `com.termux.RUN_COMMAND` to start the bridge. It cannot install Termux for you.

A cgo-off `agentfoldd` does not need glibc, so the bridge can run in Termux without the Ubuntu guest. Cursor's `agent` binary still needs a glibc environment. Use the CLI build that matches that guest. Do not put Termux or `agent` inside the APK.

## Desktop or server

```bash
cd bridge
go test ./...
CGO_ENABLED=0 go build -o agentfoldd .
./agentfoldd -mock          # UI practice, no Cursor account
./agentfoldd                # real agent, after `agent login`
```

The bridge binds to `127.0.0.1:8787` and writes a bearer token to `~/.config/agentfold/token` (mode 600). It prints the path, not the token. Do not publish that file.

Point the app at the bridge with an SSH local forward, or run the app's host screen against `http://127.0.0.1:8787` on a device that shares that network namespace. Passing `-allow-remote` listens beyond localhost. Do that only on a network you trust. Anyone with the token can read files the bridge can read and can start agents.

## Android app

A versioned install file is the signed release APK, `dist/agentfold-<versionName>.apk`, built with `./gradlew :app:releaseApk`. That needs the signing key in `~/.config/agentfold/keystore.properties`. It will not upgrade a debug install. Debug builds are for development. From `apps/android`, with Android SDK 36 and JDK 17 or 21:

```bash
./gradlew :app:assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

On a phone that already has the app installed, force-stop it after install so the old process does not keep running.

The signed APK for a version is attached to that version's GitHub release. There is no F-Droid or Play listing. See [RELEASING.md](RELEASING.md).

## First launch

1. In the Ubuntu guest, run `scripts/install-host.sh`. That builds `agentfoldd`, installs the supervisor on port 8788, and copies the `agentfold` command into Termux when that bin directory is visible. Then open Agentfold and tap **Start bridge**. The first start waits while proot boots. It does not mean the phone cannot run the bridge.
2. Local loopback accepts a missing token. For any other host, paste the token in Settings.
3. Run `agent login` on the host if Settings says the agent is not signed in. Settings does not show the status text.
4. Start a chat, set the working folder, and leave approval on **Ask** until you trust the folder.

Practice mode (`-mock` or `AGENTFOLD_MOCK=1`) replies without a Cursor account. Use it for screenshots and for checking the UI.

Practice mode is what Settings shows when the bridge was started with `-mock`. The capture is the same Release notes session used in the README, on a Fold. It is not a personal chat.

<img src="screenshots/settings.png" alt="Settings in practice mode" width="480">
