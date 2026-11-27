#!/usr/bin/env bash
# Parse `cmd device_state print-states`.
# API 36 pixel_fold names the unfolded posture OPENED, not OPEN.
# Names match exactly, so OPEN does not select HALF_OPENED.

posture_id_from() {
  local name="$1"
  local states="$2"
  printf '%s\n' "$states" | sed -n "s/.*identifier=\\([0-9][0-9]*\\), name='${name}'.*/\\1/p" | head -n 1
}

open_posture_id() {
  local states="$1" id
  id="$(posture_id_from OPENED "$states")"
  if [[ -z "$id" ]]; then
    id="$(posture_id_from OPEN "$states")"
  fi
  printf '%s' "$id"
}
