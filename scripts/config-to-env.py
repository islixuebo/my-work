#!/usr/bin/env python3
"""把两级 YAML 配置转换成 Compose 需要的 .env（KEY=VALUE）。"""
import os
import sys
from pathlib import Path

# 环境变量 -> .config.yaml 中的点分路径
MAPPING = {
    "AI_ACCOUNT_KEY": "app.encryption_key",
    "MONGO_USER": "mongo.user",
    "MONGO_PASSWORD": "mongo.password",
}


def parse_yaml(path: Path) -> dict:
    values = {}
    section = None
    for raw in path.read_text(encoding="utf-8").splitlines():
        line = raw.strip()
        if not line or line.startswith("#") or ":" not in line:
            continue
        key, value = line.split(":", 1)
        key = key.strip()
        value = value.strip().strip('"').strip("'")
        indent = len(raw) - len(raw.lstrip())
        if indent == 0:
            section = key if value == "" else None
            full_key = key
        else:
            if section is None:
                raise ValueError(f"{path} 中 {key} 缩进无效，缺少父级")
            full_key = f"{section}.{key}"
        if value == "":
            continue
        if value.startswith("<") and value.endswith(">"):
            raise ValueError(f"{path} 中 {full_key} 仍是占位符，请先填写真实值")
        values[full_key] = value
    return values


def main() -> int:
    root = Path(__file__).resolve().parent.parent
    src = Path(sys.argv[1]) if len(sys.argv) > 1 else root / ".config.yaml"
    dst = Path(sys.argv[2]) if len(sys.argv) > 2 else root / ".env"
    if not src.exists():
        print(f"缺少配置文件 {src}，请先 cp config.example.yaml .config.yaml 并填写真实值", file=sys.stderr)
        return 1
    try:
        values = parse_yaml(src)
    except (OSError, ValueError) as exc:
        print(f"读取配置失败: {exc}", file=sys.stderr)
        return 1
    missing = [path for path in MAPPING.values() if not values.get(path)]
    if missing:
        print(f"配置缺少必填项: {', '.join(missing)}", file=sys.stderr)
        return 1
    lines = [f"{env_key}={values[path]}" for env_key, path in MAPPING.items()]
    dst.write_text("\n".join(lines) + "\n", encoding="utf-8")
    os.chmod(dst, 0o600)
    print(f"已从 {src.name} 生成 {dst.name}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
