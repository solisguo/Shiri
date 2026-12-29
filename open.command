#!/bin/zsh
set -euo pipefail
app="$HOME/Applications/Shiri.app"
agent="$HOME/Library/LaunchAgents/local.shiri.workbench.plist"
if [[ ! -d "$app" ]]; then
  echo "请先运行 install.command。" >&2
  exit 1
fi
domain="gui/$(id -u)"
if [[ -e "$agent" ]] && ! launchctl print "$domain/local.shiri.workbench" >/dev/null 2>&1; then
  launchctl bootstrap "$domain" "$agent"
fi
for i in {1..20}; do
  if curl --noproxy '*' --max-time 2 -fs http://127.0.0.1:3334/api/status >/dev/null; then break; fi
  sleep 0.25
done
open "$app"
