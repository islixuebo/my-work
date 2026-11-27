#!/usr/bin/env python3
"""把扁平 YAML 配置转换成 Compose 需要的 .env（KEY=VALUE）。"""
import os
import sys
from pathlib import Path

REQUIRED = ("ai_account_key", "mongo_user", "mongo_password")


def parse_flat_yaml(path: Path) -> dict:
    values = {}
    for raw in path.read_text(encoding="utf-8").splitlines():
        line = raw.strip()
        if not line or line.startswith("#") or ":" not in line:
            continue
        key, value = line.split(":", 1)
        value = value.strip().strip('"').strip("'")
        if value.startswith("<") and value.endswith(">"):
            raise ValueError(f"{path} 中 {key} 仍是占位符，请先填写真实值")
        values[key.strip()] = value
    return values


def main() -> int:
    root = Path(__file__).resolve().parent.parent
    src = Path(sys.argv[1]) if len(sys.argv) > 1 else root / "config.yaml"
    dst = Path(sys.argv[2]) if len(sys.argv) > 2 else root / ".env"
    if not src.exists():
        print(f"缺少配置文件 {src}，请先 cp config.example.yaml config.yaml 并填写真实值", file=sys.stderr)
        return 1
    try:
        values = parse_flat_yaml(src)
    except (OSError, ValueError) as exc:
        print(f"读取配置失败: {exc}", file=sys.stderr)
        return 1
    missing = [key for key in REQUIRED if key not in values or not values[key]]
    if missing:
        print(f"配置缺少必填项: {', '.join(missing)}", file=sys.stderr)
        return 1
    lines = [f"{key.upper()}={values[key]}" for key in REQUIRED]
    dst.write_text("\n".join(lines) + "\n", encoding="utf-8")
    os.chmod(dst, 0o600)
    print(f"已从 {src.name} 生成 {dst.name}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
