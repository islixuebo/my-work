#!/usr/bin/env bash
# 在宿主机（本机 ARM 或任意架构）构建离线镜像包，供线上无网络环境 docker load 使用。
# 用法：
#   ./build.sh amd64          # 默认：构建线上 x64 镜像，导出 deploy/images/myamin-images-amd64.tar
#   ./build.sh arm64 --local  # 构建本机 arm64 镜像并本地 podman compose up（用于本机验证）
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
ARCH="${1:-amd64}"
LOCAL="${2:-}"
GOARCH="$ARCH"
case "$ARCH" in
  amd64|arm64) ;;
  *) echo "仅支持 amd64 / arm64"; exit 1 ;;
esac

export PATH="$HOME/.local/go/bin:$PATH"
cd "$ROOT"

echo "==> 1/5 交叉编译 Go 后端 (linux/$GOARCH)"
(cd server && CGO_ENABLED=0 GOOS=linux GOARCH="$GOARCH" go build -o server-bin ./cmd/server)

echo "==> 2/5 准备后端镜像 context（CA 证书 + 时区）"
cp /etc/ssl/certs/ca-certificates.crt server/ca-certificates.crt
mkdir -p server/Asia
cp /usr/share/zoneinfo/Asia/Shanghai server/Asia/Shanghai

echo "==> 3/5 构建前端静态文件（架构无关）"
(cd web && { [ -d node_modules/.bin/vue-tsc ] || npm install --no-audit --no-fund; } && npm run build)

echo "==> 4/5 构建镜像 (--platform linux/$ARCH)"
podman build --platform "linux/$ARCH" -f server/Dockerfile -t "myamin-server:$ARCH" server
podman build --platform "linux/$ARCH" -f web/Dockerfile -t "myamin-web:$ARCH" web
podman pull --platform "linux/$ARCH" docker.io/library/mongo:9.0

echo "==> 5/5 清理 context 临时文件"
rm -f server/server-bin server/ca-certificates.crt server/Asia/Shanghai
rmdir server/Asia 2>/dev/null || true

if [ "$LOCAL" = "--local" ]; then
  echo "==> 本地启动 (podman compose, ARCH=$ARCH)"
  python3 "$ROOT/scripts/config-to-env.py" "$ROOT/.config.yaml" "$ROOT/.env"
  export ARCH
  export DOCKER_HOST="unix:///run/user/$(id -u)/podman/podman.sock"
  podman compose up -d --force-recreate
  echo "本机访问 http://localhost:8088"
else
  echo "==> 导出离线镜像包"
  mkdir -p deploy/images
  podman pull --platform "linux/$ARCH" docker.io/library/caddy:2-alpine
  podman save --format docker-archive \
    -o "deploy/images/myamin-images-$ARCH.tar" \
    "docker.io/library/mongo:9.0" "docker.io/library/caddy:2-alpine" "myamin-server:$ARCH" "myamin-web:$ARCH"
  cp compose.yaml config.example.yaml "deploy/"
  echo "导出完成：deploy/images/myamin-images-$ARCH.tar（连同 deploy/compose.yaml/config.example.yaml）"
  echo "线上部署：docker load -i deploy/images/myamin-images-$ARCH.tar && docker compose -f deploy/compose.yaml up -d"
fi
