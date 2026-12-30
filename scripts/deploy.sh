#!/bin/sh
set -eu

cd "$(dirname "$0")/.."

host=${1:?用法: scripts/deploy.sh user@host}
dir=${DEPLOY_DIR:-/opt/food4agent}
arch=${GOARCH:-amd64}

case "$dir" in
  *[!A-Za-z0-9/_-]*|/) echo "DEPLOY_DIR 无效" >&2; exit 1 ;;
  /*) ;;
  *) echo "DEPLOY_DIR 必须是绝对路径" >&2; exit 1 ;;
esac
case $arch in
  amd64|arm64) ;;
  *)
    echo "GOARCH 只允许 amd64 或 arm64"
    exit 1
    ;;
esac

case ${2:-server} in
  server)
    GOARCH="$arch" make -C apps linux-build
    artifact="apps/server/bin/food4agent-linux-$arch"
    installer=install-remote.sh
    binary=food4agent-server
    ;;
  agents)
    GOARCH="$arch" make -C apps agents-linux
    artifact="apps/agents/bin/agents-linux-$arch"
    installer=install-agents.sh
    binary=food4agent-agents
    ;;
  *) echo "无效的部署目标" >&2; exit 1 ;;
esac
test -f "$artifact"

echo "上传到 $host:$dir"
stage=$(ssh "$host" 'mktemp -d /tmp/food4agent.XXXXXXXXXX')
case "$stage" in
  *[!a-zA-Z0-9./]*) exit 1 ;;
  /tmp/food4agent.??????????) ;;
  *) echo "无法创建临时部署目录" >&2; exit 1 ;;
esac
trap 'ssh "$host" "rm -f $stage/$binary $stage/install-remote.sh && rmdir $stage"' EXIT
scp "$artifact" "$host:$stage/$binary"
scp "scripts/$installer" "$host:$stage/install-remote.sh"

if ssh "$host" '[ "$(id -u)" -eq 0 ]'; then
  ssh "$host" "sh $stage/install-remote.sh '$dir'"
else
  ssh -t "$host" "sudo sh $stage/install-remote.sh '$dir'"
fi

echo "$binary 部署完成"
