#!/usr/bin/env bash
# 修复 TreeRAG-postgres unhealthy / dependency failed
# 仅适用于首次部署、库内无业务数据。会删除 postgres 数据卷。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
cd "${ROOT_DIR}"

log() { printf '[fix-pg] %s\n' "$*"; }
die() { printf '[fix-pg][ERROR] %s\n' "$*" >&2; exit 1; }

[[ -f .env ]] || die "缺少 .env"
[[ -f docker-compose.yml ]] || die "缺少 docker-compose.yml"

# shellcheck disable=SC1091
set -a
# 关闭历史展开，避免密码中的 ! 被 bash 吃掉
set +H
source .env
set +a

log "当前 postgres 状态 / 最近日志:"
docker compose ps -a postgres || true
docker logs TreeRAG-postgres --tail 60 2>&1 || true

log "检查镜像架构与磁盘..."
if ! docker image inspect paradedb/paradedb:v0.24.2-pg17 >/dev/null 2>&1; then
  if docker image inspect paradedb/paradedb:v0.22.2-pg17 >/dev/null 2>&1; then
    die "检测到旧镜像 v0.22.2（需 AVX2）。本机若无 AVX2 会 SIGILL。请换 v0.24.2-pg17 后重试"
  fi
  die "缺少 paradedb/paradedb:v0.24.2-pg17，先导入新镜像"
fi
docker image inspect paradedb/paradedb:v0.24.2-pg17 \
  --format 'Arch={{.Architecture}} Os={{.Os}}'
df -h /var/lib/docker 2>/dev/null || df -h /
free -h || true

if grep -qi 'Illegal instruction' <(docker logs TreeRAG-postgres 2>&1 | tail -100); then
  log "日志含 Illegal instruction：旧 ParadeDB 与 CPU 指令集不兼容，必须换 v0.24.2+"
fi

# 确保 compose 用新镜像并含 shm_size
sed -i.bak 's|paradedb/paradedb:v0.22.2-pg17|paradedb/paradedb:v0.24.2-pg17|g' \
  docker-compose.yml || true
if ! grep -q 'shm_size:' docker-compose.yml; then
  log "为 postgres 注入 shm_size=1gb ..."
  sed -i.bak '/container_name: TreeRAG-postgres/a\    shm_size: 1gb' docker-compose.yml
fi

log "停止全部服务..."
docker compose down

log "删除 postgres 数据卷（首次空库）..."
docker volume rm treerag_postgres-data 2>/dev/null || \
  docker volume rm "$(docker volume ls -q | grep -E 'postgres-data$' | head -1)" 2>/dev/null || \
  log "无旧卷可删（可忽略）"

log "仅启动 postgres，等待 healthy..."
docker compose up -d postgres

for attempt in $(seq 1 36); do
  status="$(docker inspect TreeRAG-postgres --format '{{.State.Health.Status}}' 2>/dev/null || echo missing)"
  log "health=${status} (${attempt}/36)"
  if [[ "${status}" == "healthy" ]]; then
    break
  fi
  if [[ "${status}" == "unhealthy" ]] || [[ "${status}" == "missing" ]]; then
    docker logs TreeRAG-postgres --tail 40 || true
  fi
  sleep 5
done

status="$(docker inspect TreeRAG-postgres --format '{{.State.Health.Status}}' 2>/dev/null || echo missing)"
[[ "${status}" == "healthy" ]] || die "postgres 仍未 healthy，见上方日志"

log "启动其余服务..."
docker compose up -d
docker compose ps

log "完成。若 app 仍起不来: docker compose logs app --tail 80"
