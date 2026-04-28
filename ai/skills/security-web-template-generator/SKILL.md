---
name: security-web-template-generator
description: Generate zip-ready phishing drill claim template packages for this repository's template library. Use when an AI needs to produce uploadable HTML/CSS template bundles for manual, lottery, benefits, or weak-password-check pages without custom JavaScript or external resources.
---

# Security Web Template Generator

Use this skill when you need to produce a template package that can be uploaded into this repository's template library.

## Goal

Output a ready-to-upload template deliverable, not just an HTML fragment. The package must be compatible with the repository runtime:

- only `HTML/CSS/包内静态资源`
- no custom JavaScript
- no external resources
- runtime logic is mounted by the system

## Package Shape

Always produce this structure as the source directory:

```text
template-package/
├── manifest.json
├── index.html
├── assets/
│   └── ...
└── preview.png   # optional
```

Then also produce a sibling ZIP archive that can be uploaded directly, for example:

```text
template-package.zip
```

Before writing files, read:

- [template-package-spec.md](ai/skills/security-web-template-generator/references/template-package-spec.md)

If the user wants authoring guidance or examples, also read:

- [template-package-spec.md](docs/template-package-spec.md)
- [template-authoring-guide.md](docs/template-authoring-guide.md)

## Workflow

1. Determine the target `template_type`:
   - `manual`
   - `lottery`
   - `benefits`
   - `weak-password-check`
2. Start from the matching starter skeleton in `ai/skills/security-web-template-generator/assets/starters/`.
3. Preserve required runtime slots and text bindings.
4. Implement styling with inline `<style>` or local CSS assets only.
5. Keep all images, fonts, icons, and backgrounds inside `assets/`.
6. Do not add `<script>`, inline event handlers, CDN links, or `@import` external styles.
7. Create the final ZIP archive automatically instead of asking the user to compress it by hand.
8. If shell execution is available, prefer the built-in script:
   - `python3 scripts/package_template.py /path/to/template-package`
   If you must use the standard `zip` command, ensure `manifest.json` and `index.html` are at the root of the ZIP archive, NOT wrapped inside an outer folder:
   - `cd /path/to/template-package && zip -r ../template-package.zip .`
9. Return:
   - the source package tree
   - the ZIP output path
   - the contents of the files you created or updated

## Required Runtime Markers

The HTML must keep these bindings:

- `data-sca-text="page-title"`
- `data-sca-text="page-subtitle"`
- `data-sca-slot="interactive-root"`
- `data-sca-slot="status-root"`

Optional bindings:

- `data-sca-text="activity-description"`
- `data-sca-text="footer-note"`

## Output Rules

- `manifest.json` must use `runtime_mode: "standard"`
- `entry_html` must be `index.html`
- `supported_runtime_version` must be `1`
- `template_key` must be lowercase and URL-safe
- `template_type` must match the actual page intent
- no hidden dependencies on project-specific JS

## Validation Checklist

Before finishing, verify all of the following:

- package contains `manifest.json`
- package contains `index.html`
- final deliverable includes a `.zip` file
- no `.js/.mjs/.cjs` files
- no external `src` or `href`
- no inline `<script>`
- no `onClick`/`onclick` or other inline DOM event handlers
- required runtime markers still exist

## Starter Selection

- `ai/skills/security-web-template-generator/assets/starters/manual-basic/`
- `ai/skills/security-web-template-generator/assets/starters/lottery-basic/`
- `ai/skills/security-web-template-generator/assets/starters/benefits-basic/`
- `ai/skills/security-web-template-generator/assets/starters/weak-check-basic/`

When the user wants a brand new design direction, keep the starter structure but replace the presentation freely.
