#!/bin/sh
set -eu
dir=${1:?缺少部署目录}
case "$dir" in
  *[!A-Za-z0-9/_-]*|/) echo "部署目录无效" >&2; exit 1 ;;
  /*) ;;
  *) echo "部署目录必须是绝对路径" >&2; exit 1 ;;
esac
binary="$(cd "$(dirname "$0")" && pwd)/food4agent-agents"
test -f "$dir/agents.env" || { echo "请先配置 $dir/agents.env" >&2; exit 1; }
systemd-run --quiet --wait --pipe --property="EnvironmentFile=$dir/agents.env" "$binary" --check-config
install -m 755 "$binary" "$dir/food4agent-agents"
cat > /etc/systemd/system/food4agent-agents.service <<UNIT
[Unit]
Description=food4agent operations
After=network-online.target food4agent.service

[Service]
DynamicUser=yes
WorkingDirectory=$dir
EnvironmentFile=$dir/agents.env
ExecStart=$dir/food4agent-agents
Restart=on-failure
RestartSec=10
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
InaccessiblePaths=-$dir/data -$dir/env -$dir/agents.env

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable food4agent-agents
systemctl restart food4agent-agents
systemctl --no-pager --full status food4agent-agents
