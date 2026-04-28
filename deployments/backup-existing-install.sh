#!/usr/bin/env bash

set -Eeuo pipefail
umask 077

APP_NAME="${APP_NAME:-souvenir-claim-app}"
SERVICE_NAME="${SERVICE_NAME:-${APP_NAME}}"
APP_ROOT="${APP_ROOT:-/opt/souvenir-claim-app}"
ENV_DIR="${ENV_DIR:-/etc/${SERVICE_NAME}}"
ENV_FILE="${ENV_FILE:-${ENV_DIR}/app.env}"
APP_CONFIG_FILE="${APP_CONFIG_FILE:-${APP_ROOT}/config.server.json}"
RUNTIME_CONFIG_FILE="${RUNTIME_CONFIG_FILE:-${APP_ROOT}/web/public/static/js/runtime-config.override.js}"
OUTPUT_ROOT="${OUTPUT_ROOT:-/root}"
TIMESTAMP="${TIMESTAMP:-$(date '+%Y%m%d-%H%M%S')}"
BACKUP_DIR="${OUTPUT_ROOT}/${APP_NAME}-backup-${TIMESTAMP}"
ARCHIVE_PATH="${BACKUP_DIR}.tar.gz"

MYSQL_HOST="${MYSQL_HOST:-}"
MYSQL_PORT="${MYSQL_PORT:-}"
MYSQL_DATABASE="${MYSQL_DATABASE:-}"
MYSQL_USER="${MYSQL_USER:-}"
MYSQL_PASSWORD="${MYSQL_PASSWORD:-}"
MYSQLDUMP_BIN="${MYSQLDUMP_BIN:-}"

log() {
  printf '\n[%s] %s\n' "$(date '+%F %T')" "$*"
}

fail() {
  echo "错误: $*" >&2
  exit 1
}

require_root() {
  if [[ "${EUID}" -ne 0 ]]; then
    fail "请使用 root 运行，例如：sudo bash deploy/backup-existing-install.sh"
  fi
}

read_json_section_value() {
  local file="$1"
  local section="$2"
  local key="$3"
  [[ -f "${file}" ]] || return 1

  awk -v section="${section}" -v key="${key}" '
    $0 ~ "\"" section "\"[[:space:]]*:[[:space:]]*\\{" { in_section=1; next }
    in_section && $0 ~ "^[[:space:]]*\\}[[:space:]]*,?[[:space:]]*$" { in_section=0 }
    in_section {
      pattern = "\"" key "\"[[:space:]]*:[[:space:]]*\""
      if ($0 ~ pattern) {
        line = $0
        sub(".*\"" key "\"[[:space:]]*:[[:space:]]*\"", "", line)
        sub("\".*", "", line)
        print line
        exit
      }
    }
  ' "${file}"
}

read_env_value() {
  local file="$1"
  local key="$2"
  [[ -f "${file}" ]] || return 1
  sed -n "s/^${key}=//p" "${file}" | head -n 1
}

mysqldump_cmd() {
  if [[ -n "${MYSQLDUMP_BIN}" ]]; then
    [[ -x "${MYSQLDUMP_BIN}" ]] || fail "MYSQLDUMP_BIN 不可执行: ${MYSQLDUMP_BIN}"
    printf '%s\n' "${MYSQLDUMP_BIN}"
    return
  fi
  if command -v mysqldump >/dev/null 2>&1; then
    command -v mysqldump
    return
  fi
  if command -v mariadb-dump >/dev/null 2>&1; then
    command -v mariadb-dump
    return
  fi
  fail "未找到 mysqldump 或 mariadb-dump"
}

mysqldump_supports_option() {
  local dump_bin="$1"
  local option="$2"
  "${dump_bin}" --help 2>/dev/null | grep -Fq -- "${option}"
}

load_mysql_config() {
  if [[ -z "${MYSQL_HOST}" ]]; then
    MYSQL_HOST="$(read_json_section_value "${APP_CONFIG_FILE}" "mysql" "host" || true)"
  fi
  if [[ -z "${MYSQL_PORT}" ]]; then
    MYSQL_PORT="${MYSQL_PORT:-3306}"
  fi
  if [[ -z "${MYSQL_USER}" ]]; then
    MYSQL_USER="$(read_json_section_value "${APP_CONFIG_FILE}" "mysql" "user" || true)"
  fi
  if [[ -z "${MYSQL_PASSWORD}" ]]; then
    MYSQL_PASSWORD="$(read_json_section_value "${APP_CONFIG_FILE}" "mysql" "password" || true)"
  fi
  if [[ -z "${MYSQL_DATABASE}" ]]; then
    MYSQL_DATABASE="$(read_json_section_value "${APP_CONFIG_FILE}" "mysql" "database" || true)"
  fi

  [[ -n "${MYSQL_HOST}" ]] || MYSQL_HOST="127.0.0.1"
  [[ -n "${MYSQL_PORT}" ]] || MYSQL_PORT="3306"
  [[ -n "${MYSQL_USER}" ]] || fail "无法确定 MySQL 用户，请通过 MYSQL_USER 传入"
  [[ -n "${MYSQL_PASSWORD}" ]] || fail "无法确定 MySQL 密码，请通过 MYSQL_PASSWORD 传入"
  [[ -n "${MYSQL_DATABASE}" ]] || fail "无法确定 MySQL 数据库名，请通过 MYSQL_DATABASE 传入"
}

capture_service_metadata() {
  local meta_dir="${BACKUP_DIR}/meta"
  mkdir -p "${meta_dir}"

  systemctl cat "${SERVICE_NAME}" > "${meta_dir}/systemd.cat.txt" 2>/dev/null || true
  systemctl show "${SERVICE_NAME}" -p FragmentPath -p DropInPaths -p EnvironmentFiles \
    > "${meta_dir}/systemd.show.txt" 2>/dev/null || true

  grep -Rns "TRANSPORT_PRIVATE_KEY_PEM\|SUBMISSION_ENCRYPTION_KEY\|SESSION_SECRET" \
    /etc/systemd/system "${ENV_DIR}" "${APP_ROOT}" > "${meta_dir}/secret-locations.txt" 2>/dev/null || true
}

backup_files() {
  local config_dir="${BACKUP_DIR}/config"
  mkdir -p "${config_dir}"

  [[ -f "${APP_CONFIG_FILE}" ]] || fail "未找到应用配置: ${APP_CONFIG_FILE}"
  cp -a "${APP_CONFIG_FILE}" "${config_dir}/"

  if [[ -f "${ENV_FILE}" ]]; then
    cp -a "${ENV_FILE}" "${config_dir}/"
  fi
  if [[ -f "${RUNTIME_CONFIG_FILE}" ]]; then
    cp -a "${RUNTIME_CONFIG_FILE}" "${config_dir}/"
  fi
  if [[ -f "/etc/systemd/system/${SERVICE_NAME}.service" ]]; then
    cp -a "/etc/systemd/system/${SERVICE_NAME}.service" "${config_dir}/"
  fi
  if [[ -d "/etc/systemd/system/${SERVICE_NAME}.service.d" ]]; then
    cp -a "/etc/systemd/system/${SERVICE_NAME}.service.d" "${config_dir}/"
  fi
}

dump_database() {
  local dump_file="${BACKUP_DIR}/database/${MYSQL_DATABASE}.sql"
  local dump_bin
  local dump_args=()
  dump_bin="$(mysqldump_cmd)"
  mkdir -p "${BACKUP_DIR}/database"

  dump_args+=(
    -h "${MYSQL_HOST}"
    -P "${MYSQL_PORT}"
    -u "${MYSQL_USER}"
    --single-transaction
    --quick
    --skip-lock-tables
    --default-character-set=utf8mb4
    --hex-blob
    --routines
    --triggers
  )
  if mysqldump_supports_option "${dump_bin}" "--set-gtid-purged"; then
    dump_args+=(--set-gtid-purged=OFF)
  fi
  dump_args+=(--databases "${MYSQL_DATABASE}")

  log "导出 MySQL 数据库 ${MYSQL_DATABASE}"
  MYSQL_PWD="${MYSQL_PASSWORD}" "${dump_bin}" "${dump_args[@]}" > "${dump_file}"

  sha256sum "${dump_file}" > "${dump_file}.sha256"
}

resolve_transport_private_key() {
  local value=""

  if [[ -n "${TRANSPORT_PRIVATE_KEY_PEM:-}" ]]; then
    value="${TRANSPORT_PRIVATE_KEY_PEM}"
  elif [[ -f "${ENV_FILE}" ]]; then
    value="$(read_env_value "${ENV_FILE}" "TRANSPORT_PRIVATE_KEY_PEM" || true)"
  fi

  if [[ -z "${value}" && -f "${BACKUP_DIR}/meta/systemd.cat.txt" ]]; then
    value="$(sed -n 's/.*TRANSPORT_PRIVATE_KEY_PEM=//p' "${BACKUP_DIR}/meta/systemd.cat.txt" | head -n 1)"
  fi

  printf '%s' "${value}"
}

write_key_bundle() {
  local key_file="${BACKUP_DIR}/config/key-material.env"
  local session_secret
  local submission_key
  local transport_key
  local admin_base_path
  local frontend_base_url
  local admin_frontend_base_url

  session_secret="$(read_json_section_value "${APP_CONFIG_FILE}" "session" "secret" || true)"
  submission_key="$(read_env_value "${ENV_FILE}" "SUBMISSION_ENCRYPTION_KEY" || true)"
  transport_key="$(resolve_transport_private_key)"
  admin_base_path="$(read_json_section_value "${APP_CONFIG_FILE}" "security" "adminBasePath" || true)"
  frontend_base_url="$(read_json_section_value "${APP_CONFIG_FILE}" "security" "frontendBaseUrl" || true)"
  admin_frontend_base_url="$(read_json_section_value "${APP_CONFIG_FILE}" "security" "adminFrontendBaseUrl" || true)"

  {
    echo "# 敏感备份文件，请妥善保管"
    echo "APP_NAME=${APP_NAME}"
    echo "SERVICE_NAME=${SERVICE_NAME}"
    echo "APP_ROOT=${APP_ROOT}"
    echo "APP_CONFIG_FILE=${APP_CONFIG_FILE}"
    echo "ENV_FILE=${ENV_FILE}"
    echo "MYSQL_HOST=${MYSQL_HOST}"
    echo "MYSQL_PORT=${MYSQL_PORT}"
    echo "MYSQL_DATABASE=${MYSQL_DATABASE}"
    echo "MYSQL_USER=${MYSQL_USER}"
    [[ -n "${session_secret}" ]] && echo "SESSION_SECRET=${session_secret}"
    [[ -n "${submission_key}" ]] && echo "SUBMISSION_ENCRYPTION_KEY=${submission_key}"
    [[ -n "${admin_base_path}" ]] && echo "ADMIN_BASE_PATH=${admin_base_path}"
    [[ -n "${frontend_base_url}" ]] && echo "FRONTEND_BASE_URL=${frontend_base_url}"
    [[ -n "${admin_frontend_base_url}" ]] && echo "ADMIN_FRONTEND_BASE_URL=${admin_frontend_base_url}"
    if [[ -n "${transport_key}" ]]; then
      echo "TRANSPORT_PRIVATE_KEY_PEM<<__EOF__"
      printf '%s\n' "${transport_key//\\n/$'\n'}"
      echo "__EOF__"
    fi
  } > "${key_file}"
}

archive_backup() {
  log "打包备份目录"
  tar -C "${OUTPUT_ROOT}" -czf "${ARCHIVE_PATH}" "$(basename "${BACKUP_DIR}")"
  sha256sum "${ARCHIVE_PATH}" > "${ARCHIVE_PATH}.sha256"
}

main() {
  require_root
  mkdir -p "${BACKUP_DIR}"

  log "加载现有配置"
  load_mysql_config

  log "备份应用配置与 systemd 信息"
  backup_files
  capture_service_metadata

  dump_database
  write_key_bundle
  archive_backup

  cat <<EOF

备份完成：
  目录: ${BACKUP_DIR}
  压缩包: ${ARCHIVE_PATH}
  校验: ${ARCHIVE_PATH}.sha256

恢复旧数据并正常解密查看时，至少要同时保留：
  1. 数据库 SQL 文件
  2. config.server.json
  3. app.env
  4. key-material.env

EOF
}

main "$@"
