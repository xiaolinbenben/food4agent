#!/bin/sh
set -eu
dir=${1:?缺少部署目录}
case "$dir" in
  *[!A-Za-z0-9/_-]*|/|"") echo "部署目录无效" >&2; exit 1 ;;
  /*) ;;
  *) echo "部署目录必须是绝对路径" >&2; exit 1 ;;
esac
binary="$(cd "$(dirname "$0")" && pwd)/food4agent-server"
test -f "$binary" || { echo "缺少服务程序" >&2; exit 1; }

# 生产密钥由服务器保管。环境文件缺失时不能当成新安装重新生成。
if [ ! -f "$dir/env" ] || ! awk '
  /^[[:space:]]*ENCRYPTION_KEY[[:space:]]*=/ {keys++}
  /^[[:space:]]*SQLITE_PATH[[:space:]]*=/ {paths++}
  END {exit !(keys==1 && paths==1)}
' "$dir/env"; then
  echo "缺少生产配置或存在重复项，请核对 $dir/env 中原有的 SQLITE_PATH 和 ENCRYPTION_KEY。部署已停止。" >&2
  exit 1
fi

# 与正式服务使用相同的 systemd 环境解析和工作目录。密钥不经过命令行。
run_configured() {
  systemd-run --quiet --wait --pipe --property="WorkingDirectory=$dir" \
    --property="EnvironmentFile=$dir/env" "$@"
}
run_configured /bin/sh -ec 'test -n "$SQLITE_PATH" && test -n "$ENCRYPTION_KEY"' || {
  echo "生产配置为空或无法加载，部署已停止。" >&2
  exit 1
}

if [ -e "$dir/food4agent" ] || [ -n "$(ls -A "$dir/data" 2>/dev/null || true)" ] || systemctl is-active --quiet food4agent; then
  run_configured "$binary" --check-config
fi
if systemctl is-active --quiet food4agent; then
  systemctl stop food4agent
fi
install -m 755 "$binary" "$dir/food4agent"
cat > /etc/systemd/system/food4agent.service <<EOF
[Unit]
Description=food4agent
After=network.target

[Service]
WorkingDirectory=$dir
EnvironmentFile=$dir/env
ExecStart=$dir/food4agent
Restart=on-failure
RestartSec=2

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable food4agent
# 首次密码只发往部署终端，正常重启不再输出。
run_configured "$dir/food4agent" --init
systemctl restart food4agent
systemctl --no-pager --full status food4agent
