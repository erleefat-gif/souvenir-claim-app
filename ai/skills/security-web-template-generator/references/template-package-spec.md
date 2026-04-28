# Template Package Spec

## Required Files

```text
manifest.json
index.html
assets/**        # optional but recommended
preview.png      # optional
```

The final deliverable should include:

- the source directory above
- a sibling `.zip` archive that is ready to upload

## `manifest.json`

Required fields:

```json
{
  "template_key": "phishing-manual-blue",
  "name": "蓝色邮件演练模板",
  "description": "适用于邮件点击后表单收集的标准模板。",
  "template_type": "manual",
  "runtime_mode": "standard",
  "entry_html": "index.html",
  "supported_runtime_version": 1
}
```

Optional fields:

- `author`
- `preview_image`

## Allowed `template_type`

- `manual`
- `lottery`
- `benefits`
- `weak-password-check`

## HTML Rules

Must include:

- `data-sca-text="page-title"`
- `data-sca-text="page-subtitle"`
- `data-sca-slot="interactive-root"`
- `data-sca-slot="status-root"`

Optional:

- `data-sca-text="activity-description"`
- `data-sca-text="footer-note"`

## Forbidden Content

- any `.js/.mjs/.cjs` file
- `<script>`
- inline handlers such as `onclick=`
- external `http://`, `https://`, `//`
- CSS `@import` from external URLs

## Runtime Contract

The system will inject runtime scripts and mount:

- dynamic form rendering
- secure submit flow
- analytics
- lottery flow
- benefits flow
- weak-password-check flow

Template authors only provide layout and styling.
