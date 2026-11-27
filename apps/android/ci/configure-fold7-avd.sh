#!/usr/bin/env bash
# Point a pixel_fold AVD at Galaxy Z Fold 7 panel sizes.
# Cover 1080x2520, inner 1968x2184. Fails if the AVD was not created.
set -euo pipefail

name="${1:-fold7}"
cfg="${HOME}/.android/avd/${name}.avd/config.ini"
if [[ ! -f "$cfg" ]]; then
  echo "Fold 7 AVD config not found: $cfg" >&2
  exit 1
fi

set_kv() {
  local key="$1" value="$2"
  if grep -q "^${key}=" "$cfg"; then
    sed -i "s|^${key}=.*|${key}=${value}|" "$cfg"
  else
    printf '%s=%s\n' "$key" "$value" >> "$cfg"
  fi
}

# Drop the stock skin so the panel sizes below are the ones that boot.
sed -i '/^skin\./d' "$cfg"

set_kv hw.lcd.width 1968
set_kv hw.lcd.height 2184
set_kv hw.lcd.density 420
set_kv hw.initialOrientation portrait
set_kv hw.sensor.hinge yes
set_kv hw.sensor.hinge.count 1
set_kv hw.sensor.hinge.type 0
set_kv hw.sensor.hinge.sub_type 0
set_kv hw.sensor.hinge.ranges 0-180
set_kv hw.sensor.hinge.defaults 180
set_kv hw.sensor.hinge.areas 2184-0-1-0
# CLOSED is device state 0 on API 36. The cover panel is that posture.
set_kv hw.sensor.posture_list 0,1,2,3
set_kv hw.sensor.hinge.fold_to_displayRegion.0.1_at_posture 0
set_kv hw.displayRegion.0.1.width 1080
set_kv hw.displayRegion.0.1.height 2520

echo "Fold 7 panels written to $cfg"
grep -E '^(hw\.lcd\.|hw\.displayRegion|hw\.sensor\.hinge)' "$cfg"
