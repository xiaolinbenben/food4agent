#!/bin/sh
# Run while the application is stopped. Archive the database and all skill data together.
set -eu
umask 077
dir=${1:-/opt/food4agent/data}
target=${2:?请指定数据目录以外的备份路径}
test -d "$dir" && test -n "$(ls -A "$dir")" || { echo "数据目录不存在或为空" >&2; exit 1; }
dir=$(cd "$dir" && pwd -P)
target=$(cd "$(dirname "$target")" && pwd -P)/$(basename "$target")
case "$target" in "$dir"/*) echo "备份文件不能位于数据目录内" >&2; exit 1 ;; esac
if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet food4agent; then
  echo "请先停止 food4agent 服务，确保数据库和文件一致" >&2
  exit 1
fi
tmp=$(mktemp "$target.tmp.XXXXXX")
trap 'rm -f "$tmp"' EXIT
tar -czf "$tmp" -C "$dir" .
tar -tzf "$tmp" >/dev/null
ln "$tmp" "$target"
echo "备份完成 $target"
