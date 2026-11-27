#!/usr/bin/env bash
# Parser check. No emulator.
set -euo pipefail
source "$(dirname "$0")/postures.sh"

sample="$(cat <<'EOF'
Supported states: [
  DeviceState{identifier=0, name='CLOSED', app_accessible=true},
  DeviceState{identifier=1, name='HALF_OPENED', app_accessible=true},
  DeviceState{identifier=2, name='OPENED', app_accessible=true},
  DeviceState{identifier=3, name='REAR_DISPLAY_MODE', app_accessible=true},
]
EOF
)"

closed="$(posture_id_from CLOSED "$sample")"
half="$(posture_id_from HALF_OPENED "$sample")"
opened="$(posture_id_from OPENED "$sample")"
open="$(posture_id_from OPEN "$sample")"
unfolded="$(open_posture_id "$sample")"

[[ "$closed" == "0" ]] || { echo "CLOSED parsed as [$closed]"; exit 1; }
[[ "$half" == "1" ]] || { echo "HALF_OPENED parsed as [$half]"; exit 1; }
[[ "$opened" == "2" ]] || { echo "OPENED parsed as [$opened]"; exit 1; }
[[ -z "$open" ]] || { echo "OPEN matched [$open]; exact names only"; exit 1; }
[[ "$unfolded" == "2" ]] || { echo "open posture parsed as [$unfolded]"; exit 1; }

legacy="$(cat <<'EOF'
DeviceState{identifier=0, name='CLOSED', app_accessible=true},
DeviceState{identifier=1, name='OPEN', app_accessible=true},
EOF
)"
[[ "$(open_posture_id "$legacy")" == "1" ]] || { echo "legacy OPEN was not used"; exit 1; }

echo "posture ids ok"
