# 代码缺陷审计与修复 Spec

## Why
对当前 Go 单体应用进行全面的代码审查，识别安全漏洞、错误处理缺陷、并发问题、输入验证缺失、逻辑错误、性能问题和代码质量问题，并制定修复计划。

## What Changes
- 修复令牌生成的模偏差和随机数错误忽略问题
- 修复配置文件和日志文件权限过于宽松的问题
- 修复限流中间件的 TOCTOU 竞态条件
- 修复 CSRF 失败详情泄露到标准输出的问题
- 修复 X-Forwarded-For 信任链验证不足的问题
- 修复 CORS 配置中 `*` 与 Credentials 共存的问题
- 修复日志中间件 Goroutine 泄漏问题
- 修复会话销毁时忽略保存错误的问题
- 修复 Redis 管道执行错误被忽略的问题
- 修复日志红名单路径硬编码问题
- 添加 `client_access_events` 表的 `link_hash` 索引
- 清理未使用的代码

## Impact
- Affected specs: 安全核心功能、中间件、数据库架构
- Affected code: internal/handlers/token.go, internal/handlers/config.go, internal/middleware/*.go, internal/db/schema.go, internal/session/session.go, internal/routes/routes.go

## ADDED Requirements

### Requirement: 安全令牌生成
系统 SHALL 使用密码学安全的随机数生成器生成令牌，避免模偏差。

#### Scenario: 生成一次性令牌
- **WHEN** 系统需要生成一次性令牌
- **THEN** 使用 `crypto/rand.Int` 替代模运算，并检查随机数生成错误

### Requirement: 文件权限控制
系统 SHALL 使用最小权限原则创建敏感文件。

#### Scenario: 保存配置文件
- **WHEN** 保存 config.json
- **THEN** 使用 0600 权限，仅允许文件所有者读写

#### Scenario: 创建日志文件
- **WHEN** 创建日志文件
- **THEN** 使用 0640 权限，防止未授权访问

### Requirement: 原子限流操作
系统 SHALL 使用原子操作实现限流，避免竞态条件。

#### Scenario: 限流检查
- **WHEN** 检查请求是否超过限制
- **THEN** 使用 Redis Lua 脚本或原子 INCR+EXPIRE 操作

### Requirement: 敏感日志脱敏
系统 SHALL 避免在日志中输出敏感信息。

#### Scenario: CSRF 验证失败
- **WHEN** CSRF 验证失败
- **THEN** 记录失败事件但不输出令牌、来源等敏感字段

## MODIFIED Requirements

### Requirement: 限流中间件
**Reason**: 当前实现存在 TOCTOU 竞态条件
**Migration**: 使用 Lua 脚本替换现有的 GET+INCR 两步操作

### Requirement: 日志中间件
**Reason**: 存在 Goroutine 泄漏和硬编码路径问题
**Migration**: 添加 context 控制和动态路径匹配

## REMOVED Requirements

### Requirement: 无
**Reason**: 本次为缺陷修复，不涉及功能移除
**Migration**: 不适用
