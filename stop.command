#!/bin/zsh
set -e
label=local.shiri.workbench
domain="gui/$(id -u)"
if launchctl print "$domain/$label" >/dev/null 2>&1; then
  launchctl bootout "$domain/$label"
fi
echo '已停止本次登录期间的后台采集。下次登录或打开拾日时恢复。数据库和存档均保留。'
