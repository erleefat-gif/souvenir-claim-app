# 部署包说明

当前项目的正式发布包通过 [build-release.sh](scripts/build-release.sh) 生成，产物输出到 `release/<时间戳>/`，默认包含：

- `souvenir-claim-app-linux-amd64-<时间戳>.tar.gz`
- `souvenir-claim-app-linux-arm64-<时间戳>.tar.gz`
- `SHA256SUMS.txt`

每个压缩包内会包含：

- `souvenir-claim-app` Linux 可执行文件
- `web/public/` 页面模板与静态资源
- `config.server.example.json`
- `.env.production.example`
- `deployments/one-click-deploy.sh`
- `deployments/mysql/init.sql`
- `docs/production-security.md`

## 本地打包

```bash
cd /path/to/souvenir-claim-app
bash scripts/build-release.sh
```

如果只打一个架构：

```bash
bash scripts/build-release.sh amd64
```

## 服务器一键部署

1. 上传对应架构的压缩包到服务器
2. 解压并进入目录
3. 用 `root` 执行一键部署脚本

示例：

```bash
tar -xzf souvenir-claim-app-linux-amd64-20260331-010203.tar.gz
cd souvenir-claim-app-linux-amd64

sudo \
  SERVER_HOST=example.com \
  MYSQL_HOST=127.0.0.1 \
  MYSQL_PORT=3306 \
  MYSQL_DATABASE=diaoyu \
  MYSQL_APP_USER=diaoyu \
  MYSQL_APP_PASSWORD='replace-with-db-password' \
  ADMIN_USERNAME=admin \
  ADMIN_PASSWORD='replace-with-admin-password' \
  bash deployments/one-click-deploy.sh
```

脚本会自动完成：

- 安装 MySQL 客户端、Redis、密码哈希工具等依赖
- 将程序安装到 `/opt/souvenir-claim-app`
- 初始化数据库、建表、授权数据库用户
- 首次安装时初始化管理员用户名和 bcrypt 密码
- 首次安装时生成后台随机路径
- 写入 `config.server.json` 和运行时配置
- 安装 systemd 服务并启动应用

如果检测到已有部署（`/opt/souvenir-claim-app/config.server.json` 存在），脚本默认会保留现有管理员密码哈希、后台路径、会话密钥与提交加密密钥，不会在更新时重置。
同时，更新部署默认不会自动安装/重启 MySQL 和 Redis 服务；如需脚本托管依赖服务，请显式传 `INSTALL_MYSQL_SERVER=true` 或 `INSTALL_REDIS_SERVER=true`。

当前脚本支持这些系统环境：

- Debian / Ubuntu
- CentOS / Rocky Linux / AlmaLinux / RHEL

脚本会自动识别 `apt-get`、`dnf` 或 `yum`。

## 更新前备份

更新生产环境前，建议先在服务器执行发布包里的备份脚本：

```bash
sudo bash deployments/backup-existing-install.sh
```

脚本会一并备份：

- MySQL 数据库 SQL
- `/opt/souvenir-claim-app/config.server.json`
- `/etc/souvenir-claim-app/app.env`
- systemd 服务配置
- `SUBMISSION_ENCRYPTION_KEY`、`SESSION_SECRET`，以及能定位到的 `TRANSPORT_PRIVATE_KEY_PEM`

这样即使迁移服务器，也能恢复旧数据并正常解密查看历史提交记录。

## 原地升级

如果当前服务器上已经有旧版本，并且你想保留现有数据库、管理员账号、后台路径、提交解密密钥、传输私钥、Cookie 与代理配置，优先使用升级脚本：

```bash
sudo bash deployments/upgrade-existing-install.sh
```

升级脚本会自动：

- 先执行一份完整备份
- 读取当前 `/opt/souvenir-claim-app` 与 `/etc/souvenir-claim-app/app.env`
- 保留现有数据库连接、Redis 配置、管理员账号、后台路径
- 保留 `SUBMISSION_ENCRYPTION_KEY`
- 保留 `TRANSPORT_PRIVATE_KEY_PEM`
- 保留 `COOKIE_*`、`FORCE_HTTPS`、`HSTS_MAX_AGE`
- 保留 `TRUSTED_PROXY_CIDRS` 与 `ADMIN_ALLOWED_CIDRS`
- 默认不重装 MySQL / Redis，只升级应用文件并重启服务

如果你想在升级时覆盖某些值，可以在命令前临时指定环境变量，例如：

```bash
sudo \
  FRONTEND_ORIGIN=https://system.city1000.com \
  COOKIE_SAME_SITE=none \
  bash deployments/upgrade-existing-install.sh
```

## 关键环境变量

- `SERVER_HOST`
  站点域名或公网 IP
- `MYSQL_HOST` / `MYSQL_PORT`
  MySQL 地址
- `MYSQL_DATABASE`
  应用库名
- `MYSQL_APP_USER` / `MYSQL_APP_PASSWORD`
  应用连接数据库用的账号
- `MYSQL_ADMIN_USER` / `MYSQL_ADMIN_PASSWORD`
  可选。若应用账号无建库授权，可提供管理员账号让脚本代建数据库
- `ADMIN_USERNAME`
  初始后台用户名，默认 `admin`；更新部署时不传则沿用现有值
- `ADMIN_PASSWORD`
  仅在首次安装或你希望重置密码时传入；更新部署不传则保持现有密码
- `ADMIN_BASE_PATH`
  可选。后台路径；首次安装不传则自动生成随机路径，更新部署不传则保持现有路径
- `ADMIN_ALLOWED_CIDRS`
  可选。后台来源 IP 白名单，默认放开，建议部署后收紧
- `COOKIE_SECURE`
  HTTPS 场景建议设为 `true`

## 运行方式

部署脚本不会安装 Nginx，也不会要求站点必须挂在 80/443。

应用会作为 systemd 服务常驻运行，你可以直接通过命令行管理：

```bash
systemctl status souvenir-claim-app
systemctl restart souvenir-claim-app
systemctl stop souvenir-claim-app
systemctl start souvenir-claim-app
```

公网暴露、端口映射或四层/七层代理可继续由你现有的防火墙或外部代理层处理。

## 数据库初始化说明

[init.sql](deployments/mysql/init.sql) 负责创建当前业务运行所需的核心表：

- `import_records`
- `imported_users`
- `generated_links`
- `souvenirs`
- `lottery_prizes`
- `lottery_draw_records`

奖池默认数据仍由应用启动时的 `EnsureSchema` 自动补齐，这样默认奖项只维护一份代码来源。
