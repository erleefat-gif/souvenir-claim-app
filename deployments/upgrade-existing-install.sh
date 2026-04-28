#!/usr/bin/env bash

set -Eeuo pipefail

APP_NAME="${APP_NAME:-souvenir-claim-app}"
PACKAGE_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APP_ROOT="${APP_ROOT:-/opt/souvenir-claim-app}"
SERVICE_NAME="${SERVICE_NAME:-souvenir-claim-app}"
ENV_DIR="/etc/${SERVICE_NAME}"
ENV_FILE="${ENV_DIR}/app.env"
APP_CONFIG_FILE="${APP_ROOT}/config.server.json"
RUNTIME_CONFIG_FILE="${APP_ROOT}/web/public/static/js/runtime-config.override.js"
BACKUP_BEFORE_UPGRADE="${BACKUP_BEFORE_UPGRADE:-true}"
BACKUP_OUTPUT_ROOT="${BACKUP_OUTPUT_ROOT:-/root}"

log() {
  printf '\n[%s] %s\n' "$(date '+%F %T')" "$*"
}

fail() {
  echo "错误: $*" >&2
  exit 1
}

require_root() {
  if [[ "${EUID}" -ne 0 ]]; then
    fail "请使用 root 运行，例如：sudo bash deploy/upgrade-existing-install.sh"
  fi
}

require_package_layout() {
  [[ -x "${PACKAGE_ROOT}/${APP_NAME}" ]] || fail "未找到可执行文件：${PACKAGE_ROOT}/${APP_NAME}"
  [[ -d "${PACKAGE_ROOT}/web/public" ]] || fail "未找到 web/public 目录"
  [[ -x "${PACKAGE_ROOT}/deploy/one-click-deploy.sh" ]] || fail "未找到 deploy/one-click-deploy.sh"
  [[ -x "${PACKAGE_ROOT}/deploy/backup-existing-install.sh" ]] || fail "未找到 deploy/backup-existing-install.sh"
}

require_existing_deployment() {
  [[ -f "${APP_CONFIG_FILE}" ]] || fail "未检测到现有部署配置：${APP_CONFIG_FILE}"
}

is_var_set() {
  local name="$1"
  [[ -n "${!name+x}" ]]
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

read_runtime_config_value() {
  local file="$1"
  local key="$2"
  [[ -f "${file}" ]] || return 1
  sed -n "s/.*${key}[[:space:]]*:[[:space:]]*\"\\([^\"]*\\)\".*/\\1/p" "${file}" | head -n 1
}

load_existing_values() {
  EXISTING_FRONTEND_ORIGIN="$(read_env_value "${ENV_FILE}" "FRONTEND_BASE_URL" || true)"
  if [[ -z "${EXISTING_FRONTEND_ORIGIN}" ]]; then
    EXISTING_FRONTEND_ORIGIN="$(read_json_section_value "${APP_CONFIG_FILE}" "security" "frontendBaseUrl" || true)"
  fi

  EXISTING_API_ORIGIN="$(read_runtime_config_value "${RUNTIME_CONFIG_FILE}" "API_BASE_URL" || true)"
  if [[ -z "${EXISTING_API_ORIGIN}" ]]; then
    EXISTING_API_ORIGIN="${EXISTING_FRONTEND_ORIGIN}"
  fi

  EXISTING_MYSQL_HOST="$(read_json_section_value "${APP_CONFIG_FILE}" "mysql" "host" || true)"
  EXISTING_MYSQL_USER="$(read_json_section_value "${APP_CONFIG_FILE}" "mysql" "user" || true)"
  EXISTING_MYSQL_PASSWORD="$(read_json_section_value "${APP_CONFIG_FILE}" "mysql" "password" || true)"
  EXISTING_MYSQL_DATABASE="$(read_json_section_value "${APP_CONFIG_FILE}" "mysql" "database" || true)"
  EXISTING_REDIS_ADDR="$(read_json_section_value "${APP_CONFIG_FILE}" "redis" "addr" || true)"
  EXISTING_REDIS_PASSWORD="$(read_json_section_value "${APP_CONFIG_FILE}" "redis" "password" || true)"
  EXISTING_ADMIN_USERNAME="$(read_json_section_value "${APP_CONFIG_FILE}" "admin" "username" || true)"
  EXISTING_SESSION_SECRET="$(read_json_section_value "${APP_CONFIG_FILE}" "session" "secret" || true)"

  EXISTING_ADMIN_BASE_PATH="$(read_env_value "${ENV_FILE}" "ADMIN_BASE_PATH" || true)"
  if [[ -z "${EXISTING_ADMIN_BASE_PATH}" ]]; then
    EXISTING_ADMIN_BASE_PATH="$(read_json_section_value "${APP_CONFIG_FILE}" "security" "adminBasePath" || true)"
  fi

  EXISTING_SUBMISSION_ENCRYPTION_KEY="$(read_env_value "${ENV_FILE}" "SUBMISSION_ENCRYPTION_KEY" || true)"
  EXISTING_COOKIE_SECURE="$(read_env_value "${ENV_FILE}" "COOKIE_SECURE" || true)"
  EXISTING_COOKIE_DOMAIN="$(read_env_value "${ENV_FILE}" "COOKIE_DOMAIN" || true)"
  EXISTING_COOKIE_SAME_SITE="$(read_env_value "${ENV_FILE}" "COOKIE_SAME_SITE" || true)"
  EXISTING_FORCE_HTTPS="$(read_env_value "${ENV_FILE}" "FORCE_HTTPS" || true)"
  EXISTING_HSTS_MAX_AGE="$(read_env_value "${ENV_FILE}" "HSTS_MAX_AGE" || true)"
  EXISTING_TRUSTED_PROXY_CIDRS="$(read_env_value "${ENV_FILE}" "TRUSTED_PROXY_CIDRS" || true)"
  EXISTING_ADMIN_ALLOWED_CIDRS="$(read_env_value "${ENV_FILE}" "ADMIN_ALLOWED_CIDRS" || true)"
  EXISTING_TRANSPORT_PRIVATE_KEY_PEM="$(read_env_value "${ENV_FILE}" "TRANSPORT_PRIVATE_KEY_PEM" || true)"
}

resolve_effective_values() {
  if ! is_var_set FRONTEND_ORIGIN && [[ -n "${EXISTING_FRONTEND_ORIGIN}" ]]; then
    FRONTEND_ORIGIN="${EXISTING_FRONTEND_ORIGIN}"
  fi
  if ! is_var_set API_ORIGIN; then
    API_ORIGIN="${EXISTING_API_ORIGIN:-${FRONTEND_ORIGIN:-}}"
  fi

  if ! is_var_set MYSQL_HOST && [[ -n "${EXISTING_MYSQL_HOST}" ]]; then
    MYSQL_HOST="${EXISTING_MYSQL_HOST}"
  fi
  if ! is_var_set MYSQL_PORT; then
    MYSQL_PORT="${MYSQL_PORT:-3306}"
  fi
  if ! is_var_set MYSQL_DATABASE && [[ -n "${EXISTING_MYSQL_DATABASE}" ]]; then
    MYSQL_DATABASE="${EXISTING_MYSQL_DATABASE}"
  fi
  if ! is_var_set MYSQL_APP_USER && [[ -n "${EXISTING_MYSQL_USER}" ]]; then
    MYSQL_APP_USER="${EXISTING_MYSQL_USER}"
  fi
  if ! is_var_set MYSQL_APP_PASSWORD && [[ -n "${EXISTING_MYSQL_PASSWORD}" ]]; then
    MYSQL_APP_PASSWORD="${EXISTING_MYSQL_PASSWORD}"
  fi

  if ! is_var_set REDIS_ADDR && [[ -n "${EXISTING_REDIS_ADDR}" ]]; then
    REDIS_ADDR="${EXISTING_REDIS_ADDR}"
  fi
  if ! is_var_set REDIS_PASSWORD && [[ -n "${EXISTING_REDIS_PASSWORD}" ]]; then
    REDIS_PASSWORD="${EXISTING_REDIS_PASSWORD}"
  fi
  if ! is_var_set ADMIN_USERNAME && [[ -n "${EXISTING_ADMIN_USERNAME}" ]]; then
    ADMIN_USERNAME="${EXISTING_ADMIN_USERNAME}"
  fi
  if ! is_var_set ADMIN_BASE_PATH && [[ -n "${EXISTING_ADMIN_BASE_PATH}" ]]; then
    ADMIN_BASE_PATH="${EXISTING_ADMIN_BASE_PATH}"
  fi
  if ! is_var_set SESSION_SECRET && [[ -n "${EXISTING_SESSION_SECRET}" ]]; then
    SESSION_SECRET="${EXISTING_SESSION_SECRET}"
  fi
  if ! is_var_set SUBMISSION_ENCRYPTION_KEY && [[ -n "${EXISTING_SUBMISSION_ENCRYPTION_KEY}" ]]; then
    SUBMISSION_ENCRYPTION_KEY="${EXISTING_SUBMISSION_ENCRYPTION_KEY}"
  fi
  if ! is_var_set COOKIE_SECURE && [[ -n "${EXISTING_COOKIE_SECURE}" ]]; then
    COOKIE_SECURE="${EXISTING_COOKIE_SECURE}"
  fi
  if ! is_var_set COOKIE_DOMAIN && [[ -n "${EXISTING_COOKIE_DOMAIN}" ]]; then
    COOKIE_DOMAIN="${EXISTING_COOKIE_DOMAIN}"
  fi
  if ! is_var_set COOKIE_SAME_SITE && [[ -n "${EXISTING_COOKIE_SAME_SITE}" ]]; then
    COOKIE_SAME_SITE="${EXISTING_COOKIE_SAME_SITE}"
  fi
  if ! is_var_set FORCE_HTTPS && [[ -n "${EXISTING_FORCE_HTTPS}" ]]; then
    FORCE_HTTPS="${EXISTING_FORCE_HTTPS}"
  fi
  if ! is_var_set HSTS_MAX_AGE && [[ -n "${EXISTING_HSTS_MAX_AGE}" ]]; then
    HSTS_MAX_AGE="${EXISTING_HSTS_MAX_AGE}"
  fi
  if ! is_var_set TRUSTED_PROXY_CIDRS && [[ -n "${EXISTING_TRUSTED_PROXY_CIDRS}" ]]; then
    TRUSTED_PROXY_CIDRS="${EXISTING_TRUSTED_PROXY_CIDRS}"
  fi
  if ! is_var_set ADMIN_ALLOWED_CIDRS && [[ -n "${EXISTING_ADMIN_ALLOWED_CIDRS}" ]]; then
    ADMIN_ALLOWED_CIDRS="${EXISTING_ADMIN_ALLOWED_CIDRS}"
  fi
  if ! is_var_set TRANSPORT_PRIVATE_KEY_PEM && [[ -n "${EXISTING_TRANSPORT_PRIVATE_KEY_PEM}" ]]; then
    TRANSPORT_PRIVATE_KEY_PEM="${EXISTING_TRANSPORT_PRIVATE_KEY_PEM}"
  fi
  if ! is_var_set INSTALL_MYSQL_SERVER; then
    INSTALL_MYSQL_SERVER="false"
  fi
  if ! is_var_set INSTALL_REDIS_SERVER; then
    INSTALL_REDIS_SERVER="false"
  fi
}

run_backup_if_needed() {
  if [[ "${BACKUP_BEFORE_UPGRADE,,}" != "true" ]]; then
    log "跳过升级前备份"
    return
  fi

  log "先执行升级前备份"
  OUTPUT_ROOT="${BACKUP_OUTPUT_ROOT}" \
    APP_ROOT="${APP_ROOT}" \
    SERVICE_NAME="${SERVICE_NAME}" \
    bash "${PACKAGE_ROOT}/deploy/backup-existing-install.sh"
}

run_upgrade() {
  log "执行升级部署"
  (
    export APP_ROOT SERVICE_NAME
    export INSTALL_MYSQL_SERVER INSTALL_REDIS_SERVER
    export SERVER_HOST="${SERVER_HOST:-}"
    export FRONTEND_ORIGIN API_ORIGIN
    export MYSQL_HOST MYSQL_PORT MYSQL_DATABASE MYSQL_APP_USER MYSQL_APP_PASSWORD
    export REDIS_ADDR REDIS_PASSWORD
    export ADMIN_USERNAME ADMIN_BASE_PATH
    export SESSION_SECRET SUBMISSION_ENCRYPTION_KEY
    export COOKIE_SECURE COOKIE_DOMAIN COOKIE_SAME_SITE
    export FORCE_HTTPS HSTS_MAX_AGE TRUSTED_PROXY_CIDRS ADMIN_ALLOWED_CIDRS
    if [[ -n "${TRANSPORT_PRIVATE_KEY_PEM:-}" ]]; then
      export TRANSPORT_PRIVATE_KEY_PEM
    fi
    bash "${PACKAGE_ROOT}/deploy/one-click-deploy.sh"
  )
}

main() {
  require_root
  require_package_layout
  require_existing_deployment
  load_existing_values
  resolve_effective_values
  run_backup_if_needed
  run_upgrade
}

main "$@"
