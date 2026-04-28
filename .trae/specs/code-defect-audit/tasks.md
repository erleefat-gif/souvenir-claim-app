# Tasks
- [ ] Task 1: 修复 Critical 级别安全缺陷
  - [ ] SubTask 1.1: 修复令牌生成模偏差和随机数错误忽略 (internal/handlers/token.go)
  - [ ] SubTask 1.2: 修复配置文件权限 0644 -> 0600 (internal/handlers/config.go)
  - [ ] SubTask 1.3: 修复日志文件权限 0666 -> 0640 (internal/middleware/logging.go)
  - [ ] SubTask 1.4: 修复限流中间件 TOCTOU 竞态条件 (internal/middleware/rate_limit.go)

- [ ] Task 2: 修复 High 级别安全缺陷
  - [ ] SubTask 2.1: 移除 CSRF 调试日志中的敏感信息 (internal/routes/routes.go)
  - [ ] SubTask 2.2: 修复 X-Forwarded-For 信任链验证 (internal/middleware/admin_access.go)
  - [ ] SubTask 2.3: 修复 CORS 配置中 * 与 Credentials 共存问题 (internal/middleware/cors.go)
  - [ ] SubTask 2.4: 修复日志中间件 Goroutine 泄漏 (internal/middleware/logging.go)
  - [ ] SubTask 2.5: 修复会话销毁忽略保存错误 (internal/session/session.go)
  - [ ] SubTask 2.6: 修复 Redis 管道执行错误忽略 (internal/middleware/rate_limit.go)

- [ ] Task 3: 修复 Medium 级别缺陷
  - [ ] SubTask 3.1: 修复日志红名单路径硬编码 (internal/middleware/logging.go)
  - [ ] SubTask 3.2: 添加 client_access_events 表 link_hash 索引 (internal/db/schema.go)

- [ ] Task 4: 清理 Low 级别代码质量问题
  - [ ] SubTask 4.1: 删除未使用的代码 (internal/middleware/logging.go)
  - [ ] SubTask 4.2: 修复 config.json 保存非原子写入 (internal/handlers/config.go)

# Task Dependencies
- Task 2 依赖于 Task 1 (部分文件重叠)
- Task 3 和 Task 4 可并行执行
