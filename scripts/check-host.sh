#!/bin/sh
# Say what is missing before the Android app can talk to a bridge.
# Prints status words only. Does not print the token or account text.
set -u
if command -v agent >/dev/null 2>&1; then
  echo "agent: found"
  text=$(agent status 2>&1 || true)
  case $(printf '%s' "$text" | tr '[:upper:]' '[:lower:]') in
    *'not logged'*|*'not signed'*|*'please log in'*|*'run agent login'*)
      echo "agent login: needed"
      ;;
    '')
      echo "agent login: unknown"
      ;;
    *)
      echo "agent login: present"
      ;;
  esac
else
  echo "agent: missing"
fi
token="${AGENTFOLD_TOKEN_FILE:-$HOME/.config/agentfold/token}"
if [ -f "$token" ]; then
  echo "token file: present"
else
  echo "token file: missing"
fi
if [ -x /data/data/com.termux/files/usr/bin/agentfold ]; then
  echo "termux starter: present"
else
  echo "termux starter: missing"
fi
python3 - <<'PY'
import socket
for port in (8787, 8788):
    s = socket.socket()
    s.settimeout(0.4)
    try:
        s.connect(("127.0.0.1", port))
    except OSError:
        print(f"port {port}: closed")
    else:
        print(f"port {port}: open")
    finally:
        s.close()
PY
