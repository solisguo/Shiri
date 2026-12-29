#!/bin/zsh
set -euo pipefail
umask 077
cd "$HOME/Library/Application Support/Shiri"
[[ -f shiri.sqlite && -x shiri ]] || { echo "未找到已安装的 Shiri 数据库" >&2; exit 1; }
./shiri backup
echo "$PWD/backups"
