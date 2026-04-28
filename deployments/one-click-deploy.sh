#!/usr/bin/env bash

set -Eeuo pipefail

APP_NAME="${APP_NAME:-souvenir-claim-app}"
PACKAGE_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APP_ROOT="${APP_ROOT:-/opt/souvenir-claim-app}"
SERVICE_NAME="${SERVICE_NAME:-souvenir-claim-app}"
APP_USER="${APP_USER:-souvenir}"
APP_GROUP="${APP_GROUP:-souvenir}"
BACKEND_PORT="${BACKEND_PORT:-5002}"

ENV_DIR="/etc/${SERVICE_NAME}"
ENV_FILE="${ENV_DIR}/app.env"
SYSTEMD_FILE="/etc/systemd/system/${SERVICE_NAME}.service"
APP_CONFIG_FILE="${APP_ROOT}/config.server.json"

log() {
  printf '\n[%s] %s\n' "$(date '+%F %T')" "$*"
}

fail() {
  echo "错误: $*" >&2
  exit 1
}

require_root() {
  if [[ "${EUID}" -ne 0 ]]; then
    fail "请使用 root 运行，例如：sudo bash deployments/one-click-deploy.sh"
  fi
}

require_package_layout() {
  [[ -x "${PACKAGE_ROOT}/${APP_NAME}" ]] || fail "未找到可执行文件：${PACKAGE_ROOT}/${APP_NAME}"
  [[ -d "${PACKAGE_ROOT}/web/public" ]] || fail "未找到 web/public 目录"
}

prepare_system_user() {
  log "准备系统用户 ${APP_USER}:${APP_GROUP}"
  if ! getent group "${APP_GROUP}" >/dev/null 2>&1; then
    groupadd --system "${APP_GROUP}"
  fi
  if ! id -u "${APP_USER}" >/dev/null 2>&1; then
    useradd --system --gid "${APP_GROUP}" --home-dir "${APP_ROOT}" --shell /usr/sbin/nologin "${APP_USER}"
  fi
}

install_app_files() {
  log "安装应用文件到 ${APP_ROOT}"
  mkdir -p "${APP_ROOT}"
  rm -rf "${APP_ROOT}/web" "${APP_ROOT}/docs" "${APP_ROOT}/deploy"
  install -m 0755 "${PACKAGE_ROOT}/${APP_NAME}" "${APP_ROOT}/${APP_NAME}"
  mkdir -p "${APP_ROOT}/web"
  cp -R "${PACKAGE_ROOT}/web/public" "${APP_ROOT}/web/public"
  mkdir -p "${APP_ROOT}/deploy"
  cp -R "${PACKAGE_ROOT}/deploy/mysql" "${APP_ROOT}/deploy/mysql"
  if [[ -d "${PACKAGE_ROOT}/docs" ]]; then
    cp -R "${PACKAGE_ROOT}/docs" "${APP_ROOT}/docs"
  fi
  chown -R "${APP_USER}:${APP_GROUP}" "${APP_ROOT}"
}

write_env_file() {
  log "生成环境变量文件"
  mkdir -p "${ENV_DIR}"
  cat > "${ENV_FILE}" <<EOF
HOST=0.0.0.0
PORT=${BACKEND_PORT}
CONFIG_PATH=${APP_CONFIG_FILE}
EOF
  chmod 600 "${ENV_FILE}"
}

write_systemd_service() {
  log "生成 systemd 服务"
  cat > "${SYSTEMD_FILE}" <<EOF
[Unit]
Description=Souvenir Claim App
After=network.target redis-server.service mysql.service mariadb.service
Wants=network.target

[Service]
Type=simple
User=${APP_USER}
Group=${APP_GROUP}
WorkingDirectory=${APP_ROOT}
EnvironmentFile=${ENV_FILE}
ExecStart=${APP_ROOT}/${APP_NAME}
Restart=always
RestartSec=3
NoNewPrivileges=true
PrivateTmp=true
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF
}

restart_services() {
  log "重载并启动应用服务"
  systemctl daemon-reload
  systemctl enable --now "${SERVICE_NAME}"
  systemctl restart "${SERVICE_NAME}"
}

print_summary() {
  local server_ip
  server_ip=$(curl -s https://api64.ipify.org || curl -s https://ifconfig.me || echo "YOUR_SERVER_IP")
  
  cat <<EOF

部署完成。程序已在后台作为 systemd 服务启动。

请在浏览器中访问以下地址进入安装向导：
  http://${server_ip}:${BACKEND_PORT}

服务检查命令:
  systemctl status ${SERVICE_NAME} --no-pager
  systemctl restart ${SERVICE_NAME}
  systemctl stop ${SERVICE_NAME}
  journalctl -u ${SERVICE_NAME} -f

EOF
}

main() {
  require_root
  require_package_layout
  prepare_system_user
  install_app_files
  write_env_file
  write_systemd_service
  restart_services
  print_summary
}

main "$@"
