# AI 接手说明

这份文档给“新开会话的 AI 工具”使用，目标是在最短时间内理解当前项目状态、目录结构、关键业务流程和最近的重要改动。

## 0. 接手前先遵守的协作规矩

- 先阅读 [docs/requirement-log.md](docs/requirement-log.md)，确认最新需求口径。
- 再阅读 [docs/development-roadmap.md](docs/development-roadmap.md)，了解项目未来的开发方向与阶段目标。
- 然后阅读 [docs/short-term-implementation-plan.md](docs/short-term-implementation-plan.md)，了解短期阶段的具体落地顺序。
- 如果当前需求涉及模板生成、模板上传或模板库，请同时阅读 [docs/template-package-spec.md](docs/template-package-spec.md) 和 [docs/template-authoring-guide.md](docs/template-authoring-guide.md)。
- 每次需求发生变化时，先把变化登记到 `docs/requirement-log.md`，再继续实现。
- 每次完成一轮代码修改后，都要在当前项目 Git 仓库中做一次本地提交，保留可回退快照。

## 1. 项目定位

这是一个 Go 单体 Web 应用，用来完成以下业务：

- 后台批量导入用户
- 为用户生成专属领取链接
- 用户通过专属链接进入页面，完成纪念品选择、抽奖、福利申领或安全确认
- 后台查看和管理提交记录、链接、抽奖奖项、运行配置

当前系统不是“前后端分离多仓库”结构，而是：

- Go 后端负责 API、HTML 页面路由、鉴权、数据库读写
- 后台页面和用户页面都直接放在仓库内的 `web/public/`
- 打包时将二进制、`web/public/`、部署脚本、文档一起输出

## 2. 当前已经实现的功能

### 2.1 用户与链接

- Excel 批量导入用户
- 后台手动新增 / 编辑 / 删除用户
- 批量为用户生成专属链接
- 链接支持：
  - 过期时间
  - 最大提交次数
  - 来源模板选择
- 链接统一入口为 `/claim/{hash}`
- 根据 `generated_links.page_template` 自动渲染不同用户页

### 2.2 四个用户模板

当前有效模板一共 4 个：

1. `manual`
   页面文件：[web/public/user/7.html](public/user/7.html)
2. `lottery`
   页面文件：[web/public/user/lottery.html](public/user/lottery.html)
3. `benefits`
   页面文件：[web/public/user/benefits.html](public/user/benefits.html)
4. `weak-password-check`
   页面文件：[web/public/user/weak-password-check.html](public/user/weak-password-check.html)

另外保留了 3 个旧风格表单页：

- [web/public/user/manual-form.html](public/user/manual-form.html)
- [web/public/user/lottery-form.html](public/user/lottery-form.html)
- [web/public/user/benefits-form.html](public/user/benefits-form.html)

### 2.3 提交与抽奖

- 提交接口：`POST /api/submit`
- 抽奖配置：`GET /api/lottery/config`
- 抽奖执行：`POST /api/lottery/draw`
- 抽奖奖池后台管理已完成
- 抽中结果可关联到后续领奖提交

### 2.4 提交安全

目前系统有三层安全相关设计：

1. HTTPS
   生产建议由外部代理层提供 TLS，应用通常监听 `127.0.0.1:5002`
2. 浏览器侧提交包加密
   - 前端通过 `/api/secure/config` 获取公钥
   - 使用 `encrypted_packet`
   - 后端强制 `/api/submit` 只接收加密数据包
3. 数据库存储加密
   - `souvenirs` 中敏感字段入库前加密

### 2.5 后台能力

后台当前包含这些主页面：

- 提交记录
- 访问分析
- 系统监控
- 用户管理
- 链接管理
- 抽奖管理
- 系统配置

后台入口默认是 `/admin`，但部署时支持随机后台路径。

### 2.6 访问分析

这是最新完成的功能之一。

已实现：

- 用户页面打开事件采集
- 客户端信息采集：
  - IP
  - 设备类型
  - 浏览器
  - 操作系统
  - User-Agent
  - 浏览器稳定 `device_id`
- 提交记录中显示：
  - 来源模板
  - 关联链接用户
  - 设备类型
  - 相同设备提交次数
  - 相同 IP 访问次数
  - 相同设备访问次数
- 后台“访问分析”页支持：
  - 链接维度聚合
  - IP 明细
  - 设备明细

统计口径：

- 只统计“用户页面打开”
- 不统计 `/api/token`、`/api/submit`、`/api/secure/config` 等接口请求
- 统计范围限定在“当前链接内”
- 历史数据不回填

### 2.7 模板库

已新增全局模板库能力：

- 后台一级菜单 `模板`
- ZIP 模板包上传
- 模板版本管理
- Mock 预览与真实运行时预览
- 活动和链接按模板版本选择
- repo 内提供模板生成 skill 与模板包规范

## 3. 关键目录说明

### 3.1 后端

- [main.go](main.go)
  程序入口
- [internal/routes/](routes)
  路由定义
- [internal/handlers/](handlers)
  全部业务处理逻辑
- [internal/db/](db_cn)
  数据库初始化、连接、自动补表
- [internal/config/](config_env)
  配置结构和环境变量覆盖
- [internal/middleware/](middleware)
  CORS、日志、鉴权、传输安全
- [internal/securedata/](securedata)
  提交内容数据库加密
- [internal/securetransport/](securetransport)
  前端提交包加解密

### 3.2 前端静态资源

- [web/public/admin/](public/admin)
  后台 HTML
- [web/public/static/admin/](public/static/admin)
  后台 JS
- [web/public/static/js/](public/static/js)
  运行时配置、加密提交、访问采集等公共脚本
- [web/public/user/](public/user)
  全部用户模板页

### 3.3 运维与发布

- [deployments/](deploy)
  一键部署脚本、systemd、数据库初始化脚本
- [scripts/](scripts)
  打包脚本
- [release/](release)
  历次发布包
- [docs/](docs)
  当前项目文档

## 4. 最重要的业务文件

建议新会话优先阅读这些文件：

- [internal/routes/routes.go](internal/routes/routes.go)
  看全部入口
- [internal/handlers/link.go](internal/handlers/link.go)
  看专属链接、模板映射、`/claim/{hash}`
- [internal/handlers/submit.go](internal/handlers/submit.go)
  看用户提交主链路
- [internal/handlers/submission.go](internal/handlers/submission.go)
  看后台提交记录
- [internal/handlers/access_analytics.go](internal/handlers/access_analytics.go)
  看访问分析
- [internal/db/schema.go](internal/db/schema.go)
  看当前数据库结构自动升级逻辑
- [web/public/static/admin/dashboard.js](public/static/admin/dashboard.js)
  看后台所有页面状态和请求逻辑
- [web/public/admin/admin.html](public/admin/admin.html)
  看后台页面结构

## 5. 当前数据库核心表

最关键的表：

- `import_records`
  导入批次
- `imported_users`
  已导入用户
- `generated_links`
  用户专属链接
- `souvenirs`
  用户提交结果
- `lottery_prizes`
  抽奖奖项
- `lottery_draw_records`
  抽奖记录
- `client_access_events`
  用户页面访问事件

说明：

- `generated_links.page_template` 决定用户页模板
- `souvenirs.generated_link_id` 关联链接
- `souvenirs` 现已扩展客户端字段：
  - `client_device_id`
  - `client_device_type`
  - `client_browser`
  - `client_os`
  - `client_user_agent`

## 6. 用户页公共脚本

关键公共脚本：

- [web/public/static/js/runtime-config.js](public/static/js/runtime-config.js)
  负责 API / 前端 / 后台路径拼接、链接 hash 解析
- [web/public/static/js/secure-submit.js](public/static/js/secure-submit.js)
  负责把提交内容打包成 `encrypted_packet`
- [web/public/static/js/client-analytics.js](public/static/js/client-analytics.js)
  负责设备 ID、本地访问上报、向提交包注入 `client_context.device_id`

## 7. 运行与部署

### 7.1 本地运行

默认：

- 配置文件：`config.json`
- 端口：`5002`

命令：

```bash
go test ./...
go run .
```

### 7.2 打包

```bash
bash scripts/build-release.sh
```

产物在：

- `release/<timestamp>/`

### 7.3 生产部署

当前支持：

- 不依赖 Nginx
- 使用防火墙 / 外部代理出公网
- 应用本体作为 systemd 服务运行
- 后端通常监听 `127.0.0.1:5002`

重要文档：

- [docs/deploy-package.md](docs/deploy-package.md)
- [docs/production-security.md](docs/production-security.md)

## 8. 最近关键改动

必须知道的近期变化：

1. 链接模板彻底统一成 4 个模板，并修复了 `weak-password-check` 的后台联动
2. 链接生成和访问统一走 `/claim/{hash}`
3. 部署脚本支持更新部署保留：
   - 管理员密码哈希
   - 后台随机路径
   - 会话密钥
   - 提交加密密钥
4. `/api/submit` 已强制只接受加密提交包
5. 提交记录新增：
   - 来源模板
   - 链接用户
   - 客户端设备信息
   - 访问 / 设备统计
6. 新增后台“访问分析”页
7. 新增 `client_access_events` 表

详细历史见：

- [docs/change-log.md](docs/change-log.md)

## 9. 需要注意的技术约定

### 9.1 配置来源

- 默认从 `config.json` 读取
- 部分安全和部署参数可被环境变量覆盖
- `config_env.LoadConfig()` 是唯一总入口

### 9.2 自动补表

- 数据库迁移不是独立 migration 框架
- 当前依赖 [internal/db/schema.go](internal/db/schema.go) 的 `EnsureSchema`
- 新增表 / 新增列时要同步维护这里

### 9.3 字符集兼容

项目中存在“旧表 + 新表排序规则不完全一致”的现实情况。

因此：

- 新写的跨表字符串比较，尤其是 `device_id` / `IP` 关联，优先用字节级比较
- 最近已经在访问分析和提交记录统计中通过 `BINARY` 规避过一次排序规则冲突

### 9.4 外部依赖

`github.com/mileusna/useragent` 当前在仓库内做了 vendoring 兼容实现，位置：

- [vendor/github.com/mileusna/useragent/useragent.go](vendor/github.com/mileusna/useragent/useragent.go)

原因：

- 当前工作环境拉外网依赖不稳定
- 为保证仓库可直接编译和打包，先把接口兼容实现随仓库保留

## 10. 新会话 AI 的推荐阅读顺序

建议按这个顺序看：

1. [README.md](README.md)
2. [docs/ai-handoff.md](docs/ai-handoff.md)
3. [docs/change-log.md](docs/change-log.md)
4. [internal/routes/routes.go](internal/routes/routes.go)
5. [internal/handlers/link.go](internal/handlers/link.go)
6. [internal/handlers/submit.go](internal/handlers/submit.go)
7. [internal/handlers/submission.go](internal/handlers/submission.go)
8. [internal/handlers/access_analytics.go](internal/handlers/access_analytics.go)
9. [web/public/static/admin/dashboard.js](public/static/admin/dashboard.js)

按这个顺序，新会话通常能在较短上下文内建立完整项目模型。
