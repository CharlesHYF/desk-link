# -*- coding: utf-8 -*-
"""
把上游 remote-control 的应用名、标识和目录名换成 DeskLink 的，挑上游修复时先用它处理补丁文件
创建日期：2026-12-23
修改日期：2026-12-23
"""

import argparse
import re
import sys
from pathlib import Path

# 先处理完整的标识，再处理单独的名字，顺序不能调换。
REPLACEMENTS = [
    ("Peteroooooooo/remote-control", "CharlesHYF/desk-link"),
    ("com.rc.remote-control", "com.charleshyf.desklink"),
    ("com.remote-control.lobby", "com.charleshyf.desklink.lobby"),
    ("RemoteControlPrivacyOverlay", "DeskLinkPrivacyOverlay"),
    ("Downloads / RemoteControl", "Downloads / DeskLink"),
    ("下载 / RemoteControl", "下载 / DeskLink"),
    ('"RemoteControl"', '"DeskLink"'),
    ("Remote Control", "DeskLink"),
]

# 仓库里的包名、目录名和给上游代码打的补丁标记保持不变，只替换其余的 remote-control。
APP_NAME = re.compile(r"(?<!apps/)(?<!-p )(?<!--package )\bremote-control\b(?! patch)(?!-headless)(?!-desktop_)")


def rename_text(text: str) -> str:
    """
    返回换成 DeskLink 名字的文字
    """
    for old, new in REPLACEMENTS:
        text = text.replace(old, new)
    return APP_NAME.sub("desklink", text)


def list_files(paths: list[Path]) -> list[Path]:
    """
    把目录展开成其中的源码文件
    """
    files: list[Path] = []
    for path in paths:
        if path.is_file():
            files.append(path)
            continue
        for item in sorted(path.rglob("*")):
            if item.is_file() and item.suffix in {".rs", ".sh", ".plist", ".md", ".patch"}:
                files.append(item)
    return files


def main() -> int:
    """
    处理命令行给出的文件和目录，打印改动过的文件
    """
    parser = argparse.ArgumentParser(description="把上游的应用名换成 DeskLink")
    parser.add_argument("paths", nargs="+", type=Path)
    args = parser.parse_args()
    for path in list_files(args.paths):
        original = path.read_text(encoding="utf-8")
        renamed = rename_text(original)
        if renamed != original:
            path.write_text(renamed, encoding="utf-8")
            print(path)
    return 0


if __name__ == "__main__":
    sys.exit(main())
