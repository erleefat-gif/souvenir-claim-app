# 当前系统完整功能描述

## 系统定位

这是一个 Go 单体应用，提供"用户导入 -> 生成专属链接 -> 4 个模板页领取 / 抽奖 / 福利选择 / 安全确认 -> 加密提交 -> 后台管理与访问分析"的完整链路。

系统已演进为**活动驱动的表单收集管理系统**，具备三大核心能力：
1. 表单收集管理
2. 活动发布与投放
3. 详细数据分析后台

## 核心功能模块

### 1. 用户与链接管理

#### 用户导入
- 支持 Excel 批量导入用户
- 后台手动新增 / 编辑 / 删除用户
- 用户字段包含：邮箱、姓名、部门、用户 ID

#### 专属链接生成
- 为用户生成专属领取链接
- 链接统一入口：`/claim/{hash}`
- 链接支持配置：
  - 过期时间
  - 最大提交次数
  - 页面模板选择
  - 归属活动
  - 钉钉通知开关（首次点击通知、提交成功通知）
- 链接生命周期管理：
  - 暂停提交 / 恢复提交
  - 软删除（保留历史数据，前台按"链接不存在"处理）
  - 含已删除筛选

### 2. 活动管理

#### 活动模型
- 活动状态：草稿（draft）、已发布（published）、已下线（offline）、已归档（archived）
- 活动时间窗：开始时间、结束时间
- 活动默认配置：默认模板、默认过期天数、默认最大提交次数
- 活动模块开关：抽奖、福利、弱口令确认（通过 `activity_modules` 表管理）
- 活动洞察数据接口：`GET /admin/activities/{id}/insights`

#### 活动投放
- 投放对象管理：
  - 从全局导入用户加入投放名单
  - 活动内手动新增邮箱账号
  - 批量粘贴导入（兼容多格式）
  - 同一活动内邮箱唯一性保证
- 邮件投放：
  - SMTP 配置（支持主流邮箱预设：Gmail、Outlook、QQ、163 等）
  - 邮件模板配置
  - 批量发送批次
  - 发送结果跟踪（点击次数、提交次数、首次点击时间）
- 钉钉通知：
  - 全局钉钉机器人配置
  - 链接级通知开关
  - 首次点击通知
  - 提交成功通知

### 3. 模板系统

#### 4 个内置模板
1. **manual** - 信息收集表单
2. **lottery** - 抽奖活动页
3. **benefits** - 福利选择页
4. **weak-password-check** - 安全确认页

#### 模板库
- ZIP 模板包上传 / 目录直传
- 模板校验（manifest.json、插槽、安全限制）
- 模板版本管理
- Mock 预览与真实运行时预览
- 模板发布 / 归档 / 删除
- 模板套用活动（一键设为活动默认模板）
- 内置模板迁入模板库
- 模板下载
- 模板资源访问：`/template-assets/{version_id}/{asset}`

#### 模板规范
- 入口文件：index.html
- 运行时插槽：
  - `data-sca-text="page-title"`
  - `data-sca-text="page-subtitle"`
  - `data-sca-slot="interactive-root"`
  - `data-sca-slot="status-root"`
- 禁止项：自定义 JS、外链资源、路径穿越

### 4. 表单配置化

#### 表单定义
- 活动可绑定配置化表单
- 字段类型：文本、手机号、单选、多选、下拉、日期、地区、说明文案
- 字段校验：必填、长度、格式、默认值
- 条件逻辑：字段显示/隐藏

#### 表单渲染
- 用户侧按配置渲染表单
- 后台查看活动字段定义
- 兼容固定模板与配置化表单混合模式

### 5. 提交与抽奖

#### 提交链路
- 提交接口：`POST /api/submit`
- 强制加密提交（只接受 `encrypted_packet`）
- 提交内容数据库加密存储
- 提交记录包含：
  - 来源模板
  - 关联链接用户
  - IP 地址
  - 设备信息（设备类型、浏览器、系统、UA）
  - 相同设备提交次数
  - 相同 IP 访问次数
  - 相同设备访问次数
  - 工作流状态（workflow_status）
  - 负责人（assignee_admin_id、assignee_name）
  - 跟进时间（follow_up_at）
  - 处理时间（processed_at）
  - 表单快照（form_snapshot_json）
  - 答案数据（answers_json）

#### 提交处理工作台
- 提交流程状态管理（new、processing、completed、rejected 等）
- 负责人分配
- 备注与标签
- 批量更新
- 筛选与导出 CSV
- 提交时间线（记录所有操作历史）
- 提交备注（支持多条备注）
- 提交标签（多标签管理）

#### 抽奖系统
- 奖池管理（奖项配置）
- 抽奖执行
- 抽奖记录
- 中奖后提交领取信息

### 6. 数据分析

#### 访问分析
- 用户页面打开事件采集
- 客户端信息采集：
  - IP 地址
  - 设备类型
  - 浏览器
  - 操作系统
  - User-Agent
  - 浏览器稳定 device_id
- 统计维度：
  - 链接聚合
  - IP 明细
  - 设备明细
  - 活动维度
  - 模板维度
  - 日期范围
- 统计口径：
  - 只统计用户页面打开事件
  - 不统计接口调用
  - 统计范围限定在当前链接内
  - 历史数据不回填

#### 活动分析
- 活动总览看板
- 转化漏斗（page_view -> form_start -> submit_success）
- 活动趋势
- 热门模板 / 热门渠道
- 投放结果统计（点击率、提交率）

#### 活动事件采集
- 统一事件模型：`activity_events` 表
- 事件类型：页面访问、开始填写、提交成功
- 支持按活动、链接、设备维度统计
- 接口：`POST /api/activity-events`

### 7. 后台管理

#### 后台页面
- 活动中心（默认入口）
  - 活动列表
  - 活动详情（基础信息、表单配置、链接管理、插件配置、数据分析）
- 提交工作台
  - 提交记录列表
  - 提交详情
  - 批量操作
  - 筛选与导出
- 分析
  - 访问分析
  - 活动分析
- 用户管理
  - 用户列表
  - 用户导入
  - 批量生成链接
- 模板库
  - 模板列表
  - 模板上传
  - 模板预览
  - 版本管理
- 设置
  - 业务设置（SMTP、钉钉）
  - 奖池资产
  - 系统信息（只读）
  - 日志设置

#### 后台特性
- 左侧导航菜单（支持折叠）
- 浅色"柔和科技"主题
- 统一视觉设计 token
- 页面切换动效
- 响应式表格布局（单行优先）
- 弹窗与抽屉

### 8. 安全能力

#### 三层数据保护
1. **传输层 HTTPS**
   - 生产环境由反向代理提供 TLS
   - 应用监听 127.0.0.1:5002

2. **浏览器侧提交包加密**
   - 前端通过 `/api/secure/config` 获取公钥
   - 使用 RSA-OAEP-256 + AES-256-GCM
   - 生成 `encrypted_packet` 提交
   - 后端强制只接受加密数据包

3. **数据库存储加密**
   - souvenirs 中敏感字段入库前加密
   - AES-256-GCM 加密

#### 后台安全
- 后台随机路径
- 管理员密码 bcrypt 哈希
- 会话密钥管理
- Cookie 安全配置（Secure、SameSite）
- IP 白名单（ADMIN_ALLOWED_CIDRS）
- 代理信任网段（TRUSTED_PROXY_CIDRS）

### 9. 部署与运维

#### 发布包
- 打包脚本：`scripts/build-release.sh`
- 产物：`release/<timestamp>/`
- 包含：二进制文件、web/public、部署脚本、文档

#### 一键部署
- 部署脚本：`deployments/one-click-deploy.sh`
- 支持系统：Debian/Ubuntu、CentOS/Rocky/AlmaLinux
- 自动安装：MySQL 客户端、Redis、依赖工具
- 数据库初始化
- systemd 服务安装

#### 升级与备份
- 升级脚本：`deployments/upgrade-existing-install.sh`
- 备份脚本：`deployments/backup-existing-install.sh`
- 保留配置：管理员密码、后台路径、会话密钥、加密密钥、数据库连接

#### 系统服务
- 服务名：`souvenir-claim-app`
- 管理命令：
  ```bash
  systemctl status souvenir-claim-app
  systemctl restart souvenir-claim-app
  ```

## 数据库核心表

### 用户与链接
- `import_records` - 导入批次
- `imported_users` - 已导入用户
- `generated_links` - 用户专属链接
- `activity_delivery_recipients` - 活动投放对象

### 活动与表单
- `activities` - 活动定义
- `forms` - 表单定义
- `form_fields` - 表单字段
- `activity_modules` - 活动模块开关
- `activity_events` - 活动事件记录
- `activity_delivery_settings` - 活动投放设置
- `activity_delivery_recipients` - 活动投放对象

### 提交与抽奖
- `souvenirs` - 用户提交结果
- `lottery_prizes` - 抽奖奖项
- `lottery_draw_records` - 抽奖记录
- `submission_notes` - 提交备注
- `submission_tags` - 提交标签定义
- `submission_tag_relations` - 提交标签关联
- `submission_timeline` - 提交时间线

### 访问分析
- `client_access_events` - 用户页面访问事件

### 模板与投放
- `claim_templates` - 模板定义
- `claim_template_versions` - 模板版本
- `mail_send_batches` - 邮件发送批次
- `mail_send_items` - 邮件发送明细

## 关键入口文件

### 后端
- 程序入口：[main.go](main.go)
- 路由注册：[internal/routes/routes.go](internal/routes/routes.go)
- 配置加载：[internal/config/config.go](internal/config/config.go)
- 数据库初始化：[internal/db/schema.go](internal/db/schema.go)
- 链接逻辑：[internal/handlers/link.go](internal/handlers/link.go)
- 提交逻辑：[internal/handlers/submit.go](internal/handlers/submit.go)
- 提交记录：[internal/handlers/submission.go](internal/handlers/submission.go)
- 活动逻辑：[internal/handlers/activity.go](internal/handlers/activity.go)
- 活动事件：[internal/handlers/activity_events.go](internal/handlers/activity_events.go)
- 活动模块：[internal/handlers/activity_modules.go](internal/handlers/activity_modules.go)
- 投放逻辑：[internal/handlers/delivery.go](internal/handlers/delivery.go)
- 投放对象：[internal/handlers/delivery_recipients.go](internal/handlers/delivery_recipients.go)
- 表单逻辑：[internal/handlers/form.go](internal/handlers/form.go)
- 模板逻辑：[internal/handlers/templates.go](internal/handlers/templates.go)
- 访问分析：[internal/handlers/access_analytics.go](internal/handlers/access_analytics.go)
- 抽奖逻辑：[internal/handlers/lottery.go](internal/handlers/lottery.go)
- 抽奖管理：[internal/handlers/lottery_admin.go](internal/handlers/lottery_admin.go)
- 安全传输：[internal/handlers/secure_transport.go](internal/handlers/secure_transport.go)
- 用户导入：[internal/handlers/import.go](internal/handlers/import.go)
- 认证逻辑：[internal/handlers/auth.go](internal/handlers/auth.go)
- 系统配置：[internal/handlers/config.go](internal/handlers/config.go)
- 健康检查：[internal/handlers/health.go](internal/handlers/health.go)

## 公共接口

### 用户侧接口
- `GET /claim/{hash}` - 统一链接入口
- `GET /claim/{hash}/form` - 表单页面
- `POST /api/submit` - 提交数据（强制加密）
- `GET /api/secure/config` - 获取加密配置
- `GET /api/lottery/config` - 获取抽奖配置
- `POST /api/lottery/draw` - 执行抽奖
- `GET /api/forms/runtime` - 获取表单运行时配置
- `GET /api/templates/runtime` - 获取模板运行时配置
- `POST /api/access-events` - 上报访问事件
- `POST /api/activity-events` - 上报活动事件
- `GET /template-assets/{version_id}/{asset}` - 模板资源访问

### 后台接口
- `GET/POST /admin/activities` - 活动列表/创建
- `GET/PUT /admin/activities/{id}` - 活动详情/更新
- `GET/PUT /admin/activities/{id}/form` - 活动表单配置
- `GET/PUT /admin/activities/{id}/delivery` - 活动投放配置
- `GET /admin/activities/{id}/delivery/recipients` - 投放对象列表
- `POST /admin/activities/{id}/delivery/recipients/manual` - 手动添加投放对象
- `POST /admin/activities/{id}/delivery/recipients/bulk` - 批量导入投放对象
- `POST /admin/activities/{id}/delivery/recipients/imported-users` - 从导入用户添加
- `POST /admin/activities/{id}/delivery/test-send` - 测试发送邮件
- `POST /admin/activities/{id}/delivery/send` - 批量发送邮件
- `GET /admin/activities/{id}/delivery/batches` - 发送批次列表
- `GET /admin/activities/{id}/delivery/items` - 发送明细列表
- `GET/PUT /admin/activities/{id}/modules` - 活动模块管理
- `GET /admin/activities/{id}/insights` - 活动洞察数据
- `GET/POST /admin/templates` - 模板列表/上传
- `GET/PUT/DELETE /admin/templates/{id}` - 模板详情/更新/删除
- `GET /admin/templates/{id}/versions` - 模板版本列表
- `POST /admin/templates/{id}/versions/{version_id}/publish` - 发布模板版本
- `POST /admin/templates/{id}/versions/{version_id}/archive` - 归档模板版本
- `GET /admin/templates/{id}/versions/{version_id}/preview` - 预览模板版本
- `GET /admin/templates/{id}/versions/{version_id}/download` - 下载模板版本
- `GET /admin/submissions` - 提交记录列表
- `GET /admin/submissions/stats` - 提交统计
- `GET /admin/submissions/export` - 导出提交记录
- `POST /admin/submissions/batch-update` - 批量更新提交
- `POST /admin/submissions/batch-delete` - 批量删除提交
- `GET/PUT/DELETE /admin/submissions/{id}` - 提交详情/更新/删除
- `PUT /admin/submissions/{id}/workflow` - 更新提交工作流
- `POST /admin/submissions/{id}/notes` - 添加提交备注
- `POST /admin/submissions/{id}/tags` - 添加提交标签
- `GET /admin/access-analytics/links` - 访问分析链接列表
- `GET /admin/access-analytics/links/{hash}` - 链接访问详情
- `GET /admin/access-analytics/links/{hash}/by-ip` - 按 IP 查看访问
- `GET /admin/access-analytics/links/{hash}/by-device` - 按设备查看访问
- `POST /admin/links` - 生成链接
- `GET /admin/links` - 链接列表
- `GET/PUT /admin/links/{hash}` - 链接详情/更新
- `DELETE /admin/links/{hash}` - 删除链接
- `GET/POST /admin/users` - 用户列表/创建
- `PUT /admin/users` - 更新用户
- `DELETE /admin/users/{id}` - 删除用户
- `POST /admin/import` - 导入用户
- `GET/POST /admin/lottery/prizes` - 奖池列表/创建
- `GET/PUT /admin/lottery/prizes/{id}` - 奖项详情/更新
- `GET/POST /admin/config` - 系统配置获取/更新
- `POST /admin/config/delivery/test` - 测试邮件配置
- `POST /admin/config/notifications/test` - 测试钉钉配置
- `GET /admin/health` - 健康检查
- `GET /admin/resource` - 资源指标

## 前端静态资源

- 后台 HTML：[web/public/admin/admin.html](web/public/admin/admin.html)
- 后台 JS：[web/public/static/admin/dashboard.js](web/public/static/admin/dashboard.js)
- 后台 Partials：[web/public/static/admin/partials/](web/public/static/admin/partials/)
- 用户模板：[web/public/user/](web/public/user/)
- 公共脚本：
  - [web/public/static/js/runtime-config.js](web/public/static/js/runtime-config.js)
  - [web/public/static/js/secure-submit.js](web/public/static/js/secure-submit.js)
  - [web/public/static/js/client-analytics.js](web/public/static/js/client-analytics.js)

## 常用命令

```bash
# 测试
go test ./...

# 本地运行
go run .

# 打包发布
bash scripts/build-release.sh

# 访问服务
# 用户侧：http://localhost:5002/claim/{hash}
# 后台：http://localhost:5002/admin/login
```

## 系统现状总结

### 已完成能力
- ✅ 活动模型落地（短期阶段 1）
- ✅ 表单配置化 v1（短期阶段 2）
- ✅ 活动级分析后台 v1（短期阶段 3）
- ✅ 模板库与模板管理
- ✅ 邮件投放与钉钉通知
- ✅ 提交处理工作台
- ✅ 访问分析与设备统计
- ✅ 后台视觉升级与前端拆分

### 系统特点
- Go 单体架构，前后端不分离
- 活动驱动的业务模型
- 配置化表单与固定模板并存
- 三层数据安全防护
- 完整的部署与运维体系
- 浅色"柔和科技"主题后台
- 统一的设计 token 与动效系统
