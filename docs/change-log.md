# 项目变更记录（2026-03-31）

## 已完成改造

### 1. 链接模板与后台联动
- 修复管理台生成链接时对 `weak-password-check` 模板的前端校验问题。
- 管理后台路径支持环境变量与配置项动态化（`ADMIN_BASE_PATH`），并兼容随机后台路径。

### 2. 部署脚本与运维能力
- 一键部署脚本支持 `apt-get / dnf / yum`，并兼容 `mysql / mariadb` 客户端。
- 更新部署默认保留已有管理员密码哈希、后台路径、会话密钥与提交加密密钥。
- 更新部署默认不自动托管启动 MySQL / Redis（可通过环境变量显式开启）。
- 保持 systemd 后台服务运行，不依赖 Nginx。

### 3. 用户管理与会话稳定性
- 修复新增用户时 `id: ""` 导致的“无效请求格式”问题（前后端均已兼容）。
- 增加会话 Cookie 容错：旧签名或损坏 Cookie 不再直接导致“会话初始化失败”。

### 4. 链接可访问性
- 补充用户页面路由（`/lottery.html`、`/benefits.html`、`/weak-password-check.html` 等）。
- 链接生成逻辑统一为 `/claim/{hash}` 形式，减少静态路径依赖。

## 本次新增功能（提交记录）

目标：在“提交记录”中标识数据来源模板，并显示该链接对应用户名称。

### 后端
- 提交记录列表/详情查询增加关联：
  - `souvenirs.generated_link_id -> generated_links.page_template`
  - `generated_links.user_id -> imported_users.username`
- 返回字段新增：
  - `source_page_template`
  - `source_page_template_label`
  - `linked_user_id`
  - `linked_username`
- 导出 CSV 增加列：
  - 来源模板
  - 链接用户
- 关键词搜索范围增加：
  - 来源模板
  - 链接用户（名称/ID）

### 前端
- 提交记录列表新增两列：
  - 来源模板
  - 链接用户
- 提交详情弹窗新增只读字段：
  - 来源模板
  - 链接用户
- 空值场景统一展示“未关联链接”或 `-`，兼容历史数据。

## 影响说明
- 对历史已存在的提交记录向后兼容；未关联链接的数据会显示为“未关联链接”。
- 不改变原有提交写入逻辑，仅在查询与展示层补充关联信息。

## 本次安全加固（提交包加密强制化）

目标：避免 `/api/submit` 出现明文业务数据包，统一走 `encrypted_packet`。

### 已完成
- 用户表单页 `manual-form.html`、`benefits-form.html`、`lottery-form.html` 已接入 `secure-submit.js`。
- 三个页面提交逻辑已统一改为：
  - 先调用 `window.secureSubmit.encryptRequestBody(...)`
  - 再提交 `encrypted_packet` 到 `/api/submit`
- 后端 `/api/submit` 改为强制加密：
  - 未携带 `encrypted_packet` 的请求直接返回 400
  - 仅对加密包进行解密和后续业务处理

### 结果
- 新版本下，用户提交主链路不再接受明文 `formData`。
- 传输层仍需配合 HTTPS 才能达到完整链路安全（加密包是叠加保护，不替代 HTTPS）。

## 本次新增功能（客户端访问分析）

目标：补齐用户访问与提交的客户端信息采集，统计当前链接内的相同设备 / 相同 IP 行为，并在后台增加独立“访问分析”页。

### 数据库与后端
- `souvenirs` 表新增客户端字段：
  - `client_device_id`
  - `client_device_type`
  - `client_browser`
  - `client_os`
  - `client_user_agent`
- 新增 `client_access_events` 表，用于记录用户页面打开事件，字段包含：
  - `generated_link_id`
  - `link_hash`
  - `page_template`
  - `page_path`
  - `client_ip`
  - `client_device_id`
  - `client_device_type`
  - `client_browser`
  - `client_os`
  - `client_user_agent`
  - `created_at`
- `EnsureSchema` 自动补列、建表并增加索引：
  - `client_access_events(generated_link_id, created_at)`
  - `client_access_events(generated_link_id, client_ip)`
  - `client_access_events(generated_link_id, client_device_id)`
  - `souvenirs(generated_link_id, client_device_id)`
- 新增公共接口：`POST /api/access-events`
  - 请求体只接受 `device_id / link_hash / page_template / page_path`
  - 服务端自行解析 `X-Forwarded-For / RemoteAddr / User-Agent`
  - 若没有 `link_hash`，直接跳过记录，不写入噪音数据
- `/api/submit` 新增加密字段：
  - `client_context.device_id`
- 提交入库时同步写入：
  - 客户端 IP
  - 设备 ID
  - 设备类型
  - 浏览器
  - 操作系统
  - User-Agent
- 提交记录接口新增统计字段：
  - `same_device_submission_count`
  - `same_ip_access_count`
  - `same_device_access_count`

### 用户页采集
- 新增公共脚本：`web/public/static/js/client-analytics.js`
- 以下页面均已接入：
  - `7.html`
  - `lottery.html`
  - `benefits.html`
  - `weak-password-check.html`
  - `manual-form.html`
  - `lottery-form.html`
  - `benefits-form.html`
- 浏览器首次访问会生成稳定 `device_id`，存储键固定为 `souvenir_claim_device_id`
- 每个页面显式声明 `page_template / page_stage`
- 页面在 `DOMContentLoaded` 后自动上报一次页面打开事件
- 所有提交页已将 `client_context.device_id` 一并写入加密提交包

### 后台展示
- 提交记录列表新增“设备类型”列
- 提交详情弹窗新增：
  - 浏览器
  - 操作系统
  - User-Agent
  - 相同设备提交次数
  - 相同 IP 访问次数
  - 相同设备访问次数
- 新增独立菜单：`访问分析`
- 新增后台接口：
  - `GET /admin/access-analytics/links`
  - `GET /admin/access-analytics/links/{hash}`
  - `GET /admin/access-analytics/links/{hash}/by-ip`
  - `GET /admin/access-analytics/links/{hash}/by-device`
- 访问分析页支持按：
  - 链接 Hash
  - 页面模板
  - 日期范围
  进行筛选，并展示链接聚合、IP 明细、设备明细

### 统计口径说明
- 只统计用户页面打开事件，不统计接口调用
- 所有“相同 IP / 相同设备 / 相同设备提交次数”统计范围均限定为当前链接内
- 历史数据不做回填
- 用户清空浏览器存储后会被视为新设备

## 2026-04-01 升级与备份脚本

### 升级脚本
- 新增 `deployments/upgrade-existing-install.sh`
- 该脚本面向“同一台服务器原地升级”场景，默认会：
  - 先执行升级前备份
  - 自动读取当前 `/opt/souvenir-claim-app/config.server.json`
  - 自动读取当前 `/etc/souvenir-claim-app/app.env`
  - 保留现有数据库连接与 Redis 配置
  - 保留管理员账号、后台路径、会话密钥、提交解密密钥
  - 保留 `COOKIE_* / FORCE_HTTPS / HSTS_MAX_AGE`
  - 保留 `TRUSTED_PROXY_CIDRS / ADMIN_ALLOWED_CIDRS`
  - 保留 `TRANSPORT_PRIVATE_KEY_PEM`
  - 默认不重装 MySQL / Redis，只更新应用并重启服务

### 备份脚本
- 新增 `deployments/backup-existing-install.sh`
- 备份内容包含：
  - MySQL 数据库 SQL
  - `config.server.json`
  - `app.env`
  - systemd 服务配置
  - `SESSION_SECRET`
  - `SUBMISSION_ENCRYPTION_KEY`
  - 能定位到的 `TRANSPORT_PRIVATE_KEY_PEM`
- 已兼容 MariaDB / 旧版 `mysqldump`，不再强依赖 `--set-gtid-purged=OFF`

### 部署脚本增强
- `deployments/one-click-deploy.sh` 现已支持在更新部署时保留或显式传入：
  - Redis 地址与密码
  - `COOKIE_SECURE / COOKIE_DOMAIN / COOKIE_SAME_SITE`
  - `FORCE_HTTPS / HSTS_MAX_AGE`
  - `TRUSTED_PROXY_CIDRS / ADMIN_ALLOWED_CIDRS`
  - `TRANSPORT_PRIVATE_KEY_PEM`
- 生成的 `config.server.json` 不再把后台来源 IP 与代理信任网段写死为 localhost

### 发布包
- `scripts/build-release.sh` 已更新，后续发布包会自动包含：
  - `deployments/backup-existing-install.sh`
  - `deployments/upgrade-existing-install.sh`
