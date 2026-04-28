# 生产部署安全方案

这套系统现在有 3 层数据保护：

1. 传输层 HTTPS
   外网访问必须先到 Nginx 或 Caddy，由反向代理提供 TLS 证书和 HTTPS。
2. 浏览器到应用的提交包加密
   用户页面会先请求 `/api/secure/config` 获取公钥，再用 `RSA-OAEP-256 + AES-256-GCM` 生成 `encrypted_packet` 提交。
3. 数据库存储加密
   应用写入 `souvenirs` 前会先做 AES-256-GCM 加密，数据库中保存的是密文。

注意：

- 第 2 层不能替代 HTTPS。
- 如果公网直接暴露 HTTP，攻击者仍然可以窃听页面内容、篡改脚本，甚至替换公钥配置。
- 所以公网部署必须启用 HTTPS，第 2 层只作为附加保护。

## 推荐拓扑

```text
公网用户
  -> HTTPS 反向代理（Nginx / Caddy）
  -> Go 应用（127.0.0.1:5002）
  -> MySQL / Redis（仅内网可达）
```

后台建议只允许：

- 办公网 IP
- VPN 网段
- Zero Trust / WAF 白名单入口

## 环境变量

参考 [.env.production.example](.env.production.example)：

- `FRONTEND_BASE_URL`
  当前台静态站点和后端分开部署时，用它指定用户侧前端域名。
- `ADMIN_FRONTEND_BASE_URL`
  当前台后台页面和后端分开部署时，用它指定后台前端域名。
- `CORS_ALLOWED_ORIGINS`
  允许跨域调用后端接口的前端域名列表。
- `SUBMISSION_ENCRYPTION_KEY`
  用于提交数据入库前加密。必须替换成强随机密钥。
- `TRANSPORT_PRIVATE_KEY_PEM`
  用于浏览器侧提交包加密。建议在生产固定配置，不要每次重启自动生成。
- `COOKIE_SECURE=true`
  让登录 cookie 仅在 HTTPS 下发送。
- `COOKIE_DOMAIN`
  可选。若后台前端和后端在同一主域下的不同子域，可按需设置。
- `COOKIE_SAME_SITE`
  默认为 `strict`。若你的前后端跨站部署，需要结合实际场景改成 `none` 并同时启用 `COOKIE_SECURE=true`。
- `FORCE_HTTPS`
  可选。若你希望应用层也做 HTTPS 跳转，再启用它。
- `HSTS_MAX_AGE`
  可选。若你需要 HSTS，再设置为大于 0 的秒数。
- `TRUSTED_PROXY_CIDRS`
  只信任这些代理转发 `X-Forwarded-*` 头。
- `ADMIN_ALLOWED_CIDRS`
  只允许这些公网 IP / VPN 网段访问 `/admin`。

## 反向代理

仓库里已经放了两套样板：

- Nginx: [deployments/nginx/souvenir-claim.conf](deployments/nginx/souvenir-claim.conf)
- Caddy: [deployments/caddy/Caddyfile](deployments/caddy/Caddyfile)

上线前要改的只有两类值：

- 域名和证书路径
- 允许访问后台的 IP / 网段

## 私钥生成

提交包加密私钥可以用下面的命令生成：

```bash
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out transport_private_key.pem
```

把 PEM 内容写入 `TRANSPORT_PRIVATE_KEY_PEM`，或在你的进程管理器里通过安全变量注入。

## 最低上线清单

1. 绑定域名并启用 HTTPS。
2. 只让反向代理能访问 `127.0.0.1:5002`。
3. 配置 `SUBMISSION_ENCRYPTION_KEY`。
4. 配置 `TRANSPORT_PRIVATE_KEY_PEM`。
5. 配置 `COOKIE_SECURE=true`。
6. 配置 `TRUSTED_PROXY_CIDRS`。
7. 配置 `ADMIN_ALLOWED_CIDRS`。
8. 把默认后台密码改掉。

如果你不希望应用层强制跳转 HTTPS，就保持：

- `FORCE_HTTPS=false`
- `HSTS_MAX_AGE=0`

## 还建议继续做

- 后台登录限流和失败锁定
- 管理员二次验证
- MySQL 业务账号最小权限
- 备份文件再加密
- 日志轮转和集中审计
