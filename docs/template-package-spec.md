# 网页模板包规范

这份文档面向模板作者、AI 工具和后续开发，目标是统一“可上传到系统”的网页模板包格式。

## 适用范围

当前模板库只接受安全演练页面模板，支持 4 类：

- `manual`
- `lottery`
- `benefits`
- `weak-password-check`

## 上传包结构

系统当前支持两种上传方式：

- 直接上传 `.zip` 模板包
- 在后台直接选择模板目录上传

但规范上的标准交付物，仍建议同时保留“模板目录 + 同名 ZIP”。

```text
template-package/
├── manifest.json
├── index.html
├── assets/
│   └── ...
└── preview.png   # 可选

template-package.zip
```

## manifest.json

必填字段：

```json
{
  "template_key": "security-manual-clean",
  "name": "简洁表单模板",
  "description": "适用于邮件演练落地后的信息收集。",
  "template_type": "manual",
  "runtime_mode": "standard",
  "entry_html": "index.html",
  "supported_runtime_version": 1
}
```

可选字段：

- `author`
- `preview_image`

规则：

- `template_key` 只能使用小写字母、数字、`-`、`_`
- `runtime_mode` 当前固定为 `standard`
- `entry_html` 当前固定入口为 `index.html`
- `supported_runtime_version` 当前固定为 `1`

## HTML 运行时插槽

模板必须保留这些绑定点：

- `data-sca-text="page-title"`
- `data-sca-text="page-subtitle"`
- `data-sca-slot="interactive-root"`
- `data-sca-slot="status-root"`

可选绑定点：

- `data-sca-text="activity-description"`
- `data-sca-text="footer-note"`

系统会在运行时自动填充文本，并在 `interactive-root` 中挂载表单、抽奖、福利选择或弱口令确认模块。

## 禁止项

上传校验会拒绝以下内容：

- 自定义 JS 文件
- `<script>` 标签
- `onclick` 等内联事件
- 外链脚本、外链样式、外链图片
- CSS `@import` 外部地址
- 路径穿越

## 推荐写法

- 页面逻辑全部交给系统运行时
- 布局和视觉只用 HTML/CSS/包内资源
- 图片、字体、图标一律放进 `assets/`
- 用纯语义结构包裹插槽，避免把业务逻辑写死到 HTML
- 最终交付时同时保留模板目录和同名 ZIP，方便后台直接上传
