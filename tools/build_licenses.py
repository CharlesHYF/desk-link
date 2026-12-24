# -*- coding: utf-8 -*-
"""
收集桌面端用到的第三方代码的许可原文，写成随应用一起发布的清单；依赖变化后重新运行
创建日期：2026-12-24
修改日期：2026-12-24
"""

import argparse
import os
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUTPUT = ROOT / "apps/remote-control/assets/licenses.txt"
HELPER = ROOT / "apps/tailnet-helper"
RUST_TARGETS = ("aarch64-apple-darwin", "x86_64-apple-darwin", "x86_64-pc-windows-gnu")
GO_SYSTEMS = ("darwin", "windows")
FILE_PREFIXES = ("license", "licence", "copying", "copyright", "notice", "unlicense")
SOURCE_SUFFIXES = (".rs", ".go", ".html", ".toml", ".json")

HEADER = """DeskLink 使用的第三方代码和许可
Third-party code used by DeskLink, and its licenses

DeskLink 在 remote-control（https://github.com/Peteroooooooo/remote-control）的基础上修改，按 AGPL-3.0 发布，
源代码在 https://github.com/CharlesHYF/desk-link 。
DeskLink is a modified version of remote-control, released under AGPL-3.0. Its source code is at the address above.
"""

SUDOVDA_TEXT = """MIT and CC0 or Public Domain (for changes I made, please consult Microsoft for their license),
choose the least restrictive option.

The driver is based on the Indirect Display Driver sample of Microsoft, which is released under the Microsoft Public
License (MS-PL): https://github.com/microsoft/Windows-driver-samples"""

UULAN_TEXT = """MIT License

Copyright (c) 2026 jizizr

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE."""


@dataclass
class Package:
    """
    一个第三方包和它的许可
    """

    name: str
    version: str
    license_name: str
    address: str
    texts: list[str] = field(default_factory=list)


def run_command(command: list[str], folder: Path, extra: dict[str, str] | None = None) -> str:
    """
    运行命令并返回标准输出，失败时直接结束
    """
    environment = dict(os.environ)
    environment.update(extra or {})
    result = subprocess.run(command, cwd=folder, env=environment, capture_output=True, text=True, check=False)
    if result.returncode != 0:
        sys.exit(f"{' '.join(command)}\n{result.stderr}")
    return result.stdout


def list_license_files(folder: Path) -> list[Path]:
    """
    列出包目录里的许可文件；可以任选许可的包优先用 MIT，不用 GPL
    """
    found: list[Path] = []
    for path in sorted(folder.iterdir()):
        name = path.name.lower()
        is_license = name.startswith(FILE_PREFIXES) and path.suffix.lower() not in SOURCE_SUFFIXES
        if path.is_file() and is_license and "gpl" not in name:
            found.append(path)
    for path in found:
        if "mit" in path.name.lower().replace("-", ".").split("."):
            return [path]
    return found


def read_texts(folder: Path) -> list[str]:
    """
    读取包目录里的许可原文
    """
    texts: list[str] = []
    for path in list_license_files(folder):
        text = path.read_text(encoding="utf-8", errors="replace").replace("\r\n", "\n").strip()
        if text:
            texts.append(text)
    return texts


def find_rust_folder(title: str) -> Path:
    """
    按 cargo tree 显示的包名找到源码目录，工作区里的包后面写着路径
    """
    if title.endswith(")"):
        return Path(title[title.index("(") + 1 : -1])
    name, version = title.split()[:2]
    home = Path(os.environ.get("CARGO_HOME", Path.home() / ".cargo"))
    found = sorted(home.glob(f"registry/src/*/{name}-{version.removeprefix('v')}"))
    if not found:
        sys.exit(f"找不到 {title} 的源码，请先运行 cargo fetch")
    return found[0]


def collect_rust_packages() -> list[Package]:
    """
    收集各个平台的桌面端实际编译进去的 Rust 包
    """
    lines: set[str] = set()
    for target in RUST_TARGETS:
        command = ["cargo", "tree", "--offline", "-p", "remote-control", "--target", target, "-e", "normal"]
        output = run_command([*command, "--prefix", "none", "-f", "{p}|{l}|{r}"], ROOT)
        for line in output.splitlines():
            lines.add(line.removesuffix(" (*)"))

    packages: list[Package] = []
    for line in sorted(lines):
        title, license_name, address = line.split("|")
        title = title.removesuffix(" (proc-macro)")
        # 仓库自己的包没有写许可，用的是整个项目的许可。
        if license_name:
            name, version = title.split()[:2]
            packages.append(Package(name, version, license_name, address, read_texts(find_rust_folder(title))))
    return packages


def collect_go_packages() -> list[Package]:
    """
    收集 Tailscale 后台程序用到的 Go 模块
    """
    line_format = "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}"
    lines: set[str] = set()
    for system in GO_SYSTEMS:
        extra = {"GOOS": system, "GOPROXY": "off"}
        lines.update(run_command(["go", "list", "-deps", "-f", line_format, "."], HELPER, extra).splitlines())
    root = Path(run_command(["go", "env", "GOROOT"], HELPER).strip())
    version = run_command(["go", "env", "GOVERSION"], HELPER).strip()
    packages = [
        Package("Go", version, "BSD-3-Clause", "https://go.dev", [(root / "LICENSE").read_text(encoding="utf-8")])
    ]
    for line in sorted(lines):
        if line:
            name, version, folder = line.split(" ", 2)
            packages.append(Package(name, version, "", f"https://{name}", read_texts(Path(folder))))
    return packages


def list_bundled_packages() -> list[Package]:
    """
    列出不经过包管理器的第三方内容
    """
    return [
        Package("SudoVDA", "", "MIT OR CC0-1.0", "https://github.com/SudoMaker/SudoVDA", [SUDOVDA_TEXT]),
        Package("uulan", "", "MIT", "https://github.com/jizizr/uulan", [UULAN_TEXT]),
    ]


def render_list(packages: list[Package]) -> str:
    """
    先列出所有包，再列许可原文；相同的原文只写一次
    """
    lines = [HEADER]
    users: dict[str, list[str]] = {}
    originals: dict[str, str] = {}
    for package in packages:
        title = f"{package.name} {package.version}".strip()
        fields: list[str] = []
        for value in (title, package.license_name, package.address):
            if value:
                fields.append(value)

        details = " | ".join(fields)
        lines.append(details if package.texts else f"{details} | (no license file in the package)")
        for text in package.texts:
            key = " ".join(text.split())
            originals.setdefault(key, text)
            users.setdefault(key, []).append(title)
    for key, text in originals.items():
        lines.append(f"\n{'=' * 80}\n{', '.join(users[key])}\n{'-' * 80}\n{text}")
    return "\n".join(lines) + "\n"


def main() -> None:
    """
    生成清单，或用 --check 核对清单有没有过期
    """
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="只核对，不改文件")
    options = parser.parse_args()
    packages = [*list_bundled_packages(), *collect_rust_packages(), *collect_go_packages()]
    text = render_list(packages)
    if options.check:
        if not OUTPUT.is_file() or OUTPUT.read_text(encoding="utf-8") != text:
            sys.exit("许可清单已过期，请运行 python3 tools/build_licenses.py")
        return
    OUTPUT.write_text(text, encoding="utf-8")
    missing: list[str] = []
    for package in packages:
        if not package.texts:
            missing.append(f"{package.name} ({package.license_name})")
    print(f"{OUTPUT.relative_to(ROOT)}: {len(packages)} 个包，{len(text) // 1024} KB")
    print("没有许可文件的包：" + ", ".join(missing))


if __name__ == "__main__":
    main()
