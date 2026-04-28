# Agent Entry

如果你是新进入此仓库的 AI / 代码助手，请按下面顺序阅读：

1. [README.md](README.md)
2. [docs/ai-handoff.md](docs/ai-handoff.md)
3. [docs/requirement-log.md](docs/requirement-log.md)
4. [docs/change-log.md](docs/change-log.md)

## 项目一句话

这是一个 Go 单体应用，提供“用户导入 -> 生成专属链接 -> 4 个模板页领取 / 抽奖 / 福利选择 / 安全确认 -> 加密提交 -> 后台管理与访问分析”的完整链路。

## 最关键的事实

- 服务入口：[main.go](main.go)
- 路由入口：[internal/routes/routes.go](internal/routes/routes.go)
- 数据库结构自动升级在：[internal/db/schema.go](internal/db/schema.go)
- 统一链接入口是 `/claim/{hash}`
- 当前只有 4 个有效模板：`manual`、`lottery`、`benefits`、`weak-password-check`
- `/api/submit` 已强制只接受 `encrypted_packet`
- 后台已包含“访问分析”页
- 最近新增了 `client_access_events` 表和客户端设备统计

## 协作规矩

- 每次开始新的需求变更前，先查看并更新 [docs/requirement-log.md](docs/requirement-log.md)。
- 每次实际修改代码后，都必须在当前项目 Git 仓库内进行一次本地提交，便于随时回退。
- 每次需求发生变化时，都要先记录需求变更，再继续实现代码修改。

## 常用命令

```bash
go test ./...
go run .
bash scripts/build-release.sh
```
