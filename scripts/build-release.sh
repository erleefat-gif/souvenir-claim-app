#!/usr/bin/env bash

set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APP_NAME="souvenir-claim-app"
OUTPUT_ROOT="${OUTPUT_ROOT:-${ROOT_DIR}/release}"
TIMESTAMP="${TIMESTAMP:-$(date '+%Y%m%d-%H%M%S')}"
BUILD_CACHE_DIR="${BUILD_CACHE_DIR:-${ROOT_DIR}/.build-cache}"

if [[ "$#" -gt 0 ]]; then
  ARCHES=("$@")
else
  ARCHES=(amd64 arm64)
fi

RELEASE_DIR="${OUTPUT_ROOT}/${TIMESTAMP}"
mkdir -p "${RELEASE_DIR}"
mkdir -p "${BUILD_CACHE_DIR}"

log() {
  printf '\n[%s] %s\n' "$(date '+%F %T')" "$*"
}

build_arch() {
  local arch="$1"
  local stage_dir="${RELEASE_DIR}/${APP_NAME}-linux-${arch}"
  local tarball="${RELEASE_DIR}/${APP_NAME}-linux-${arch}-${TIMESTAMP}.tar.gz"

  log "构建 Linux ${arch} 发布包"
  rm -rf "${stage_dir}"
  mkdir -p "${stage_dir}/deploy/mysql" "${stage_dir}/docs" "${stage_dir}/web"

  (
    cd "${ROOT_DIR}"
    GOCACHE="${BUILD_CACHE_DIR}" GOFLAGS=-mod=vendor CGO_ENABLED=0 GOOS=linux GOARCH="${arch}" \
      go build -trimpath -ldflags="-s -w" -o "${stage_dir}/${APP_NAME}" ./cmd/server
  )

  cp -R "${ROOT_DIR}/web/public" "${stage_dir}/web/public"
  cp "${ROOT_DIR}/configs/config.server.example.json" "${stage_dir}/config.server.example.json"
  if [[ -f "${ROOT_DIR}/.env.production.example" ]]; then
    cp "${ROOT_DIR}/.env.production.example" "${stage_dir}/.env.production.example"
  fi
  cp "${ROOT_DIR}/deployments/one-click-deploy.sh" "${stage_dir}/deploy/one-click-deploy.sh"
  cp "${ROOT_DIR}/deployments/backup-existing-install.sh" "${stage_dir}/deploy/backup-existing-install.sh"
  cp "${ROOT_DIR}/deployments/upgrade-existing-install.sh" "${stage_dir}/deploy/upgrade-existing-install.sh"
  cp "${ROOT_DIR}/deployments/mysql/init.sql" "${stage_dir}/deploy/mysql/init.sql"
  cp "${ROOT_DIR}/docs/deploy-package.md" "${stage_dir}/docs/deploy-package.md"
  cp "${ROOT_DIR}/docs/production-security.md" "${stage_dir}/docs/production-security.md"

  chmod +x "${stage_dir}/${APP_NAME}" "${stage_dir}/deploy/one-click-deploy.sh" "${stage_dir}/deploy/backup-existing-install.sh" "${stage_dir}/deploy/upgrade-existing-install.sh"
  find "${stage_dir}" -name '.DS_Store' -delete

  COPYFILE_DISABLE=1 tar -czf "${tarball}" -C "${RELEASE_DIR}" "$(basename "${stage_dir}")"
}

for arch in "${ARCHES[@]}"; do
  case "${arch}" in
    amd64|arm64)
      build_arch "${arch}"
      ;;
    *)
      echo "跳过不支持的架构: ${arch}" >&2
      ;;
  esac
done

find "${RELEASE_DIR}" -name '.DS_Store' -delete

(
  cd "${RELEASE_DIR}"
  shasum -a 256 ./*.tar.gz > SHA256SUMS.txt
)

log "发布产物已生成: ${RELEASE_DIR}"
