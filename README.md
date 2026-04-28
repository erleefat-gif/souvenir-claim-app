# Souvenir Claim App

面向“纪念品申领 / 专属链接领取 / 抽奖福利领取 / 安全确认提交”的 Go 单体应用。

它同时包含：

- 后端服务：Go + Gorilla Mux
- 后台管理：`web/public/admin/admin.html` + `web/public/static/admin/dashboard.js`
- 用户侧模板页：`web/public/user/*.html`
- 部署脚本：`deployments/one-click-deploy.sh`
- 打包脚本：`scripts/build-release.sh`

## 当前已经实现的核心能力

- 用户批量导入、后台用户管理
- 为指定用户生成专属领取链接
- 4 个用户模板页：
  - `manual`
  - `lottery`
  - `benefits`
  - `weak-password-check`
- 全局模板库：
  - 内置模板迁入模板库
  - 支持 ZIP 模板包上传、预览、发布和版本管理
  - 活动和链接可直接选择已发布模板版本
- `/claim/{hash}` 统一入口，根据链接模板自动打开对应页面
- 链接过期、提交次数上限、已提交状态控制
- 抽奖奖池、抽奖记录、中奖后提交领取信息
- 提交信息传输层加密：前端 `encrypted_packet` -> 后端解密
- 提交信息数据库加密存储：`souvenirs` 中核心字段为密文
- 后台提交记录：
  - 来源模板
  - 对应链接用户
  - IP
  - 设备类型 / 浏览器 / 系统 / UA
  - 相同设备提交次数
  - 相同 IP 访问次数
  - 相同设备访问次数
- 后台“访问分析”页：
  - 链接维度聚合
  - IP 明细
  - 设备明细

## 新会话 AI 建议先读

1. [docs/ai-handoff.md](docs/ai-handoff.md)
2. [docs/development-roadmap.md](docs/development-roadmap.md)
3. [docs/short-term-implementation-plan.md](docs/short-term-implementation-plan.md)
4. [docs/change-log.md](docs/change-log.md)
5. [docs/deploy-package.md](docs/deploy-package.md)
6. [docs/production-security.md](docs/production-security.md)
7. [docs/template-package-spec.md](docs/template-package-spec.md)
8. [docs/template-authoring-guide.md](docs/template-authoring-guide.md)

## 关键入口文件

- 程序入口：[main.go](main.go)
- 路由注册：[internal/routes/routes.go](internal/routes/routes.go)
- 配置加载：[internal/config/config.go](internal/config/config.go)
- 数据库初始化与自动补表：[internal/db/schema.go](internal/db/schema.go)
- 链接逻辑：[internal/handlers/link.go](internal/handlers/link.go)
- 提交逻辑：[internal/handlers/submit.go](internal/handlers/submit.go)
- 提交记录后台接口：[internal/handlers/submission.go](internal/handlers/submission.go)
- 访问分析接口：[internal/handlers/access_analytics.go](internal/handlers/access_analytics.go)

## 本地运行

默认读取根目录 `config.json`，端口默认 `5002`：

```bash
go test ./...
go run .
```

启动后：

- 用户侧：`http://localhost:5002/claim/{hash}`
- 后台：`http://localhost:5002/admin/login`

## 发布与部署

- 打包：`bash scripts/build-release.sh`
- 发布产物：`release/<timestamp>/`
- 一键部署：`deployments/one-click-deploy.sh`
- systemd 服务名：`souvenir-claim-app`

部署细节见 [docs/deploy-package.md](docs/deploy-package.md)。
# souvenir-claim-app
