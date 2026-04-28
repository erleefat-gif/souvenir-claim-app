#!/usr/bin/env python3
"""Package a template directory into an uploadable ZIP archive."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile


def validate_template_dir(template_dir: Path) -> dict:
    manifest_path = template_dir / "manifest.json"
    entry_path = template_dir / "index.html"

    if not template_dir.exists() or not template_dir.is_dir():
        raise ValueError(f"模板目录不存在: {template_dir}")
    if not manifest_path.is_file():
        raise ValueError("模板目录缺少 manifest.json")
    if not entry_path.is_file():
        raise ValueError("模板目录缺少 index.html")

    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    template_key = str(manifest.get("template_key", "")).strip()
    if not template_key:
        raise ValueError("manifest.json 中缺少 template_key")
    return manifest


def build_zip(template_dir: Path, output_path: Path) -> None:
    with ZipFile(output_path, "w", compression=ZIP_DEFLATED) as archive:
        for file_path in sorted(template_dir.rglob("*")):
            if not file_path.is_file():
                continue
            archive.write(file_path, arcname=file_path.relative_to(template_dir).as_posix())


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="将模板目录打包成系统可上传的 ZIP。")
    parser.add_argument("template_dir", help="模板目录，目录下应包含 manifest.json 和 index.html")
    parser.add_argument("output", nargs="?", help="可选的 ZIP 输出路径")
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    template_dir = Path(args.template_dir).expanduser().resolve()

    try:
        manifest = validate_template_dir(template_dir)
    except (ValueError, json.JSONDecodeError) as exc:
        print(f"[package_template] {exc}", file=sys.stderr)
        return 1

    output_path = Path(args.output).expanduser().resolve() if args.output else template_dir.with_suffix(".zip")
    output_path.parent.mkdir(parents=True, exist_ok=True)
    build_zip(template_dir, output_path)

    print(json.dumps({
        "status": "success",
        "template_dir": str(template_dir),
        "template_key": str(manifest.get("template_key", "")).strip(),
        "zip_path": str(output_path),
    }, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
