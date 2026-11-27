#!/usr/bin/env bash
# Clean-install dev.agentfold.app on a booted emulator and check that it stays open.
# Usage: clean-install.sh <fold7|tablet> <apk>
set -euo pipefail

profile="${1:?profile must be fold7 or tablet}"
apk="${2:?apk path required}"
pkg=dev.agentfold.app
activity=dev.agentfold.app/.MainActivity
log_dir="${LOG_DIR:-${GITHUB_WORKSPACE:-/tmp}/ci-logs/${profile}}"
mkdir -p "$log_dir"

dump() {
  adb shell wm size >"$log_dir/wm-size.txt" 2>&1 || true
  adb shell wm density >"$log_dir/wm-density.txt" 2>&1 || true
  adb shell cmd device_state print-states >"$log_dir/postures.txt" 2>&1 || true
  adb logcat -d >"$log_dir/logcat.txt" 2>&1 || true
}
trap dump ERR

adb_sh() {
  adb shell "$@" | tr -d '\r'
}

wait_boot() {
  adb wait-for-device
  local i boot=""
  for i in $(seq 1 60); do
    boot="$(adb_sh getprop sys.boot_completed || true)"
    [[ "$boot" == "1" ]] && return 0
    sleep 5
  done
  echo "emulator did not finish booting" >&2
  exit 1
}

current_px() {
  adb_sh wm size | awk -F'[: x]' '/size:/{w=$(NF-1); h=$NF} END{print w, h}'
}

density() {
  adb_sh wm density | awk -F': ' '/[Dd]ensity/{d=$2} END{print d}'
}

width_dp() {
  local w h d
  read -r w h <<<"$(current_px)"
  d="$(density)"
  echo $((w * 160 / d))
}

expect_px() {
  local want_a="$1" want_b="$2" w h
  read -r w h <<<"$(current_px)"
  if [[ "$w" == "$want_a" && "$h" == "$want_b" ]] || [[ "$w" == "$want_b" && "$h" == "$want_a" ]]; then
    echo "size ${w}x${h}"
    return 0
  fi
  echo "expected ${want_a}x${want_b}, got ${w}x${h}" >&2
  exit 1
}

lock_portrait() {
  adb_sh settings put system accelerometer_rotation 0 >/dev/null || true
  adb_sh settings put system user_rotation 0 >/dev/null || true
  sleep 2
}

launch_check() {
  adb logcat -c || true
  adb_sh am force-stop "$pkg" >/dev/null || true
  adb shell am start -W -n "$activity"
  sleep 15
  local pid resumed
  pid="$(adb_sh pidof "$pkg" || true)"
  if [[ -z "$pid" ]]; then
    echo "process $pkg is not running" >&2
    exit 1
  fi
  resumed="$(adb_sh dumpsys activity activities || true)"
  if ! grep -q "$activity" <<<"$resumed"; then
    echo "MainActivity is not in the activity stack" >&2
    exit 1
  fi
  if adb logcat -d | tr -d '\r' | grep -A 2 "FATAL EXCEPTION" | grep -q "$pkg"; then
    echo "fatal crash in $pkg" >&2
    exit 1
  fi
  echo "running pid $pid"
}

install_fresh() {
  if adb_sh pm path "$pkg" | grep -q .; then
    echo "$pkg is already installed; this is not a clean device" >&2
    exit 1
  fi
  adb install "$apk"
}

posture_id() {
  local name="$1" id
  id="$(adb_sh cmd device_state print-states | sed -n "s/.*identifier=\\([0-9]*\\), name='${name}'.*/\\1/p" | head -1)"
  if [[ -z "$id" ]]; then
    id="$(adb_sh cmd device_state print-states | awk -v n="$name" 'toupper($0) ~ toupper(n) { gsub(/[^0-9].*/, "", $1); print $1; exit }')"
  fi
  printf '%s' "$id"
}

wait_boot
adb_sh input keyevent 82 >/dev/null || true

case "$profile" in
  fold7)
    closed="$(posture_id CLOSED)"
    open="$(posture_id OPEN)"
    if [[ -z "$closed" || -z "$open" ]]; then
      echo "fold postures CLOSED/OPEN were not reported" >&2
      adb_sh cmd device_state print-states >&2 || true
      exit 1
    fi
    adb_sh cmd device_state state "$closed" >/dev/null
    sleep 4
    lock_portrait
    expect_px 1080 2520
    closed_dp="$(width_dp)"
    echo "closed width ${closed_dp}dp"
    if (( closed_dp >= 600 )); then
      echo "closed Fold 7 width should be under 600dp" >&2
      exit 1
    fi
    adb_sh cmd device_state state "$open" >/dev/null
    sleep 4
    lock_portrait
    expect_px 1968 2184
    open_dp="$(width_dp)"
    echo "open width ${open_dp}dp"
    if (( open_dp < 600 )); then
      echo "open Fold 7 width should be at least 600dp" >&2
      exit 1
    fi
    ;;
  tablet)
    lock_portrait
    expect_px 2560 1600
    tablet_dp="$(width_dp)"
    echo "tablet width ${tablet_dp}dp"
    if (( tablet_dp < 600 )); then
      echo "tablet width should be at least 600dp" >&2
      exit 1
    fi
    ;;
  *)
    echo "unknown profile: $profile" >&2
    exit 1
    ;;
esac

install_fresh
launch_check
adb uninstall "$pkg"
install_fresh
launch_check
echo "clean install passed ($profile)"
