#!/bin/zsh
# Install for this user only. A fresh install waits for a project folder to be selected.
set -euo pipefail
umask 077
cd "${0:A:h}"
export PATH="$HOME/.local/bin:$HOME/.cargo/bin:$HOME/.goenv/shims:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:$PATH"
base="$HOME/Library/Application Support/Shiri"
app="$HOME/Applications/Shiri.app"
label=local.shiri.workbench
agent="$HOME/Library/LaunchAgents/$label.plist"
domain="gui/$(id -u)"
mkdir -p "$base/backups" "$HOME/Library/LaunchAgents" "$HOME/Applications"
if [[ -e "$app" && "$(plutil -extract CFBundleIdentifier raw "$app/Contents/Info.plist" 2>/dev/null || true)" != local.shiri.desktop ]]; then
  echo "$app 已被其他应用占用，未覆盖。" >&2
  exit 1
fi
stage="$(mktemp -d "$base/install.XXXXXXXX")"
trap 'rm -rf "$stage"' EXIT
native/build.sh "$stage/Shiri.app"
install -m 700 "$stage/Shiri.app/Contents/Resources/shiri-service" "$stage/shiri"
python3 - "$base" "$label" "$stage/agent.plist" <<'PY'
import os, plistlib, sys
root, label, out = sys.argv[1:]
with open(out, "wb") as f:
    plistlib.dump(dict(Label=label, ProgramArguments=[root+"/shiri"], WorkingDirectory=root,
        EnvironmentVariables=dict(PATH="/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin", HOME=os.path.expanduser("~")),
        RunAtLoad=True,KeepAlive=True,ProcessType="Background",ThrottleInterval=30,
        StandardErrorPath=root+"/service.log"), f)
PY
plutil -lint "$stage/agent.plist"
stamp="$(date '+%Y%m%d-%H%M%S')"
rollback="$base/backups/install-$stamp"
mkdir "$rollback"
[[ ! -e "$base/config.json" ]] || cp -p "$base/config.json" "$rollback/"
[[ ! -e "$base/shiri" ]] || cp -p "$base/shiri" "$rollback/"
[[ ! -e "$agent" ]] || cp -p "$agent" "$rollback/agent.plist"
was_running=0
if launchctl print "$domain/$label" >/dev/null 2>&1; then
  was_running=1
  launchctl bootout "$domain/$label"
fi
# Restore the last working installation on a migration or startup failure.
installed=0
swapped=0
migrated=0
function finish_shiri_install {
  if (( ! installed )); then
    if (( swapped )); then
      launchctl bootout "$domain/$label" 2>/dev/null || true
      [[ ! -e "$rollback/shiri" ]] || cp -p "$rollback/shiri" "$base/shiri"
      [[ ! -e "$rollback/agent.plist" ]] || cp -p "$rollback/agent.plist" "$agent"
    fi
    if (( migrated )); then
      for dbfile in shiri.sqlite shiri.sqlite-wal shiri.sqlite-shm; do
        [[ ! -f "$base/$dbfile" ]] || mv "$base/$dbfile" "$rollback/"
      done
    fi
    if (( was_running )); then
      launchctl bootstrap "$domain" "$agent" 2>/dev/null || true
    fi
    echo "安装中止，备份保留在 $rollback" >&2
  fi
  rm -rf "$stage"
}
trap finish_shiri_install EXIT
if [[ -e "$base/shiri.sqlite" ]]; then
  (cd "$base"; "$stage/shiri" backup)
elif [[ -e "$rollback/shiri" && -e "$rollback/agent.plist" ]]; then
  pg_dump -h /tmp -p 5432 -d shiri -Fc -f "$rollback/legacy.dump"
  pg_restore -l "$rollback/legacy.dump" >/dev/null
  python3 scripts/import_postgres.py "$stage/shiri.sqlite"
  if [[ -e "$base/shiri.sqlite" ]]; then
    echo '迁移中已出现其他 SQLite 库，未覆盖。' >&2
    exit 1
  fi
  mv "$stage/shiri.sqlite" "$base/"
  migrated=1
fi
(cd "$base"; "$stage/shiri" init)
swapped=1
mv "$stage/shiri" "$base/shiri"
mv "$stage/agent.plist" "$agent"
launchctl bootstrap "$domain" "$agent"
for i in {1..40}; do
  if curl --noproxy '*' --max-time 2 -fsS http://127.0.0.1:3334/api/status 2>/dev/null | grep -q '"storage":"sqlite"'; then
    if [[ -e "$app" ]]; then
      mv "$app" "$rollback/Shiri.app"
    fi
    if ! mv "$stage/Shiri.app" "$app"; then
      [[ ! -d "$rollback/Shiri.app" ]] || mv "$rollback/Shiri.app" "$app"
      exit 1
    fi
    installed=1
    echo "安装完成 $app"
    exit 0
  fi
  sleep 1
done
echo "服务启动超时，请查看 $base/service.log" >&2
exit 1
