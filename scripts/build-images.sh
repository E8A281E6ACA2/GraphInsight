#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

SHORT_SHA="$(git rev-parse --short HEAD 2>/dev/null || echo 'nogit')"
APP_VERSION="${APP_VERSION:-v0.1.0}"
IMAGE_TAG="${IMAGE_TAG:-${APP_VERSION}-${SHORT_SHA}}"
IMAGE_REGISTRY="${IMAGE_REGISTRY:-}"
PREFIX=""
if [[ -n "$IMAGE_REGISTRY" ]]; then
  PREFIX="${IMAGE_REGISTRY%/}/"
fi

GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"
PIP_INDEX_URL="${PIP_INDEX_URL:-https://pypi.tuna.tsinghua.edu.cn/simple}"
NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}"

GO_IMAGE="${GO_IMAGE:-golang:1.22-alpine}"
RUNTIME_ALPINE="${RUNTIME_ALPINE:-alpine:latest}"
if ! docker image inspect "$RUNTIME_ALPINE" >/dev/null 2>&1 && docker image inspect cache.qs.al/library/alpine:latest >/dev/null 2>&1; then
  RUNTIME_ALPINE="cache.qs.al/library/alpine:latest"
fi
PYTHON_IMAGE="${PYTHON_IMAGE:-python:3.12-slim}"
NODE_IMAGE="${NODE_IMAGE:-node:22-bookworm-slim}"
NGINX_IMAGE="${NGINX_IMAGE:-nginx:latest}"

EXPORT_DIR=""
SKIP_WEB=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --export)
      EXPORT_DIR="${2:?missing export dir}"
      shift 2
      ;;
    --skip-web)
      SKIP_WEB=1
      shift
      ;;
    *)
      echo "Unknown option: $1" >&2
      exit 2
      ;;
  esac
done

API_IMG="${PREFIX}graphinsight-api:${IMAGE_TAG}"
BACKEND_IMG="${PREFIX}graphinsight-backend:${IMAGE_TAG}"
WEB_IMG="${PREFIX}graphinsight-web:${IMAGE_TAG}"

echo "[build-images] Building ${API_IMG}..."
docker build \
  --build-arg "GO_IMAGE=${GO_IMAGE}" \
  --build-arg "RUNTIME_IMAGE=${RUNTIME_ALPINE}" \
  --build-arg "GOPROXY=${GOPROXY}" \
  -t "${API_IMG}" \
  -t "${PREFIX}graphinsight-api:latest" \
  go-backend

echo "[build-images] Building ${BACKEND_IMG}..."
docker build \
  --build-arg "PYTHON_IMAGE=${PYTHON_IMAGE}" \
  --build-arg "PIP_INDEX_URL=${PIP_INDEX_URL}" \
  -t "${BACKEND_IMG}" \
  -t "${PREFIX}graphinsight-backend:latest" \
  backend

BUILT_IMAGES=("${API_IMG}" "${BACKEND_IMG}")
if [[ "$SKIP_WEB" -eq 0 ]]; then
  echo "[build-images] Building ${WEB_IMG}..."
  docker build \
    --build-arg "NODE_IMAGE=${NODE_IMAGE}" \
    --build-arg "NGINX_IMAGE=${NGINX_IMAGE}" \
    --build-arg "NPM_REGISTRY=${NPM_REGISTRY}" \
    -t "${WEB_IMG}" \
    -t "${PREFIX}graphinsight-web:latest" \
    frontend
  BUILT_IMAGES+=("${WEB_IMG}")
fi

if [[ -n "$EXPORT_DIR" ]]; then
  mkdir -p "$EXPORT_DIR"
  OUT_TAR="${EXPORT_DIR%/}/graphinsight-images-${IMAGE_TAG}.tar.gz"
  echo "[build-images] Exporting offline archive to ${OUT_TAR}..."
  docker save "${BUILT_IMAGES[@]}" | gzip > "${OUT_TAR}"
  sha256sum "${OUT_TAR}" > "${OUT_TAR}.sha256"
  echo "[build-images] Exported: ${OUT_TAR}"
fi

echo "[build-images] Done: ${BUILT_IMAGES[*]}"
