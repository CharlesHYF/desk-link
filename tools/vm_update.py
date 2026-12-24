# -*- coding: utf-8 -*-
"""
在 Windows 测试虚拟机里检查应用内更新：没有新版、清单和安装包被改过、新版启动不了退回旧版、正常升级
创建日期：2026-12-24
修改日期：2026-12-24

两个程序要用测试公钥和测试地址编译，版本号一旧一新：
RC_UPDATE_BASE_URL=http://127.0.0.1:47990 RC_UPDATE_PUBLIC_KEY=<公钥> RC_BUILD_VERSION=<版本号> cargo build ...
更新文件由本机提供，虚拟机通过 ssh 反向转发访问，不经过网络也不改防火墙
"""

import argparse
import base64
import functools
import http.server
import json
import os
import re
import subprocess
import sys
import tempfile
import threading
import time
from pathlib import Path

from vm_installer import InstallerCheck

ROOT = Path(__file__).resolve().parent.parent
PORT = 47990
PROGRAM = r'"%ProgramFiles%\DeskLink\desklink.exe"'
# 只核对配对记录有没有保留，不会真的去连接。
PAIRED_DEVICE = "8a88e3dd7409f195fd52db2d3cba5d72ca6709bf1d94121bf3748801b40f6f5c"
RUNNING_PHASES = ("checking", "downloading", "installing")

WINDOW_SCRIPT = r"""
$lobby = @(Get-CimInstance Win32_Process -Filter "Name='desklink.exe'" | Where-Object {
  $_.SessionId -ne 0 -and $_.CommandLine -match 'desklink\.exe"?\s*(lobby( --hidden)?)?\s*$' })
"windows=$($lobby.Count) hidden=$(@($lobby | Where-Object { $_.CommandLine -match '--hidden' }).Count)"
"""


class QuietHandler(http.server.SimpleHTTPRequestHandler):
    """
    提供更新文件，不在屏幕上打印每个请求
    """

    def log_message(self, format: str, *args: object) -> None:
        """
        忽略请求日志
        """


class UpdateCheck(InstallerCheck):
    """
    装上旧版后依次换上不同的更新文件，核对每次更新的结果
    """

    def __init__(self, args: argparse.Namespace, folder: Path) -> None:
        self.args = args
        self.folder = folder
        self.served = folder / "served"
        self.served.mkdir()
        self.device = ""
        super().__init__(args.ssh, folder / "old.exe")

    def pack(self, program: str, version: str, output: Path) -> None:
        """
        把程序打成安装包
        """
        script = ROOT / "apps/remote-control/windows/make-installer.sh"
        command = ["bash", str(script), program, self.args.helper, version, str(output)]
        subprocess.run(command, check=True, stdout=subprocess.DEVNULL, timeout=180)

    def publish(self, package: Path, version: str) -> dict[str, object]:
        """
        放好安装包和签过名的清单，返回清单内容
        """
        target = self.served / "DeskLink-setup.exe"
        target.unlink(missing_ok=True)
        os.link(package, target)
        manifest = self.served / "latest.json"
        base_url = f"http://127.0.0.1:{PORT}"
        command = ["node", str(ROOT / "tools/build_manifest.mjs"), version, str(target), base_url, str(manifest)]
        environment = dict(os.environ, UPDATE_SIGNING_KEY_FILE=self.args.key)
        subprocess.run(command, check=True, stdout=subprocess.DEVNULL, env=environment, timeout=30)
        content = json.loads(manifest.read_text(encoding="utf-8"))
        assert isinstance(content, dict)
        return content

    def ask(self, *fields: str) -> str:
        """
        向虚拟机里的节点发一条请求
        """
        words = " ".join(fields)
        return self.run_windows(f"chcp 65001 >nul & {PROGRAM} ctl {words}").strip()

    def read_version(self) -> str:
        """
        读取正在运行的版本号
        """
        return self.ask("version").removeprefix("ok").strip()

    def read_update(self) -> list[str]:
        """
        读取更新状态：阶段、版本、已下载、总大小、说明
        """
        for line in self.ask("peek").splitlines():
            if line.startswith("update\t"):
                return line.split("\t")[1:]
        return ["idle", "", "0", "0", ""]

    def read_windows(self) -> str:
        """
        统计用户桌面上的首页程序
        """
        code = base64.b64encode(WINDOW_SCRIPT.encode("utf-16-le")).decode("ascii")
        found = re.search(r"windows=\d+ hidden=\d+", self.run_windows(f"powershell -NoProfile -EncodedCommand {code}"))
        return found.group(0) if found else "unknown"

    def run_update(self, seconds: int) -> list[str]:
        """
        像点了更新按钮那样开始更新，等到有结果
        """
        # 上一次的结果会显示三分钟，先删掉
        self.run_windows(r'del "%APPDATA%\com.charleshyf.desklink\update-result.json" 2>nul')
        self.ask("update-start")
        started = time.monotonic()
        while time.monotonic() - started < seconds:
            time.sleep(1.5)
            # 先看更新程序再看状态，反过来会读到它写结果之前的状态
            if self.is_updater_running() or not self.read_version():
                continue
            update = self.read_update()
            if update[0] not in RUNNING_PHASES and not self.is_updater_running():
                print(f"  用时 {time.monotonic() - started:.0f} 秒：{update}")
                return update
        return ["timeout", "", "", "", ""]

    def is_updater_running(self) -> bool:
        """
        更新程序是否还在运行
        """
        return "desklink-update.exe" in self.run_windows('tasklist /fi "imagename eq desklink-update.exe"')

    def check_step(self, step: str, update: list[str], phase: str, version: str) -> None:
        """
        核对更新结果，以及程序、设备号、配对记录和首页窗口都在
        """
        self.expect(step, "结果", update[0], phase)
        self.expect(step, "运行的版本", self.read_version(), version)
        # 首页在写完结果之后才重新打开
        for _ in range(10):
            windows = self.read_windows()
            if windows != "windows=0 hidden=0" and not self.is_updater_running():
                break
            time.sleep(1)
        self.expect(step, "首页窗口", windows, "windows=1 hidden=0")
        result = self.run_step("state")
        state = result["state"]
        assert isinstance(state, dict)
        # 更新用的目录由重新启动后的服务在 30 秒后删除，最后单独核对
        if "update" in state["files"]:
            state["files"].remove("update")
        self.expect(step, "设备号", self.check_installed(step, result), self.device)
        self.expect(step, "卸载项里的版本", state["version"], version)
        self.expect(step, "配对记录", PAIRED_DEVICE in self.ask("peek"), True)

    def run(self) -> None:
        """
        执行全部步骤
        """
        old, new = self.args.old_version, self.args.new_version
        installers = {
            "old": (self.args.old_exe, old),
            "new": (self.args.new_exe, new),
            # 程序还是旧版，装完后版本对不上，和新版启动不了一样要退回
            "wrong": (self.args.old_exe, new),
        }
        for name, (program, version) in installers.items():
            self.pack(program, version, self.folder / f"{name}.exe")
        self.upload()
        try:
            self.device = self.check_installed("安装旧版", self.run_step("install"))
            self.run_step("lobby")
            self.ask("allow-device", PAIRED_DEVICE, "Paired")

            print("没有新版")
            self.publish(self.folder / "old.exe", old)
            self.check_step("没有新版", self.run_update(20), "idle", old)

            print("清单签名不对")
            content = self.publish(self.folder / "new.exe", new)
            content["sig"] = "0" * 128
            (self.served / "latest.json").write_text(json.dumps(content), encoding="utf-8")
            self.check_step("清单签名不对", self.run_update(20), "failed", old)

            print("安装包被改过")
            self.publish(self.folder / "new.exe", new)
            changed = bytearray((self.folder / "new.exe").read_bytes())
            changed[len(changed) // 2] ^= 1
            (self.served / "DeskLink-setup.exe").unlink()
            (self.served / "DeskLink-setup.exe").write_bytes(changed)
            self.check_step("安装包被改过", self.run_update(40), "failed", old)

            print("新版启动不了")
            self.publish(self.folder / "wrong.exe", new)
            self.check_step("新版启动不了", self.run_update(180), "restored", old)

            print("正常升级")
            self.publish(self.folder / "new.exe", new)
            self.check_step("正常升级", self.run_update(120), "installed", new)
            for _ in range(15):
                files = self.run_windows(r'dir /b "%ProgramFiles%\DeskLink"')
                if "update" not in files.split():
                    break
                time.sleep(3)
            self.expect("正常升级", "更新用的目录已删除", "update" not in files.split(), True)
        finally:
            print(self.run_windows(r'type "%APPDATA%\com.charleshyf.desklink\update.log"')[-3000:])
            self.check_removed("卸载", self.run_step("uninstall"), False)
            self.run_windows("rmdir /s /q desklink-setup-check")


def main() -> int:
    """
    解析参数，启动文件服务和转发，执行检查
    """
    parser = argparse.ArgumentParser(description="在 Windows 测试虚拟机里检查应用内更新")
    parser.add_argument("--ssh", required=True, help="虚拟机的 ssh 地址，例如 user@192.0.2.10")
    parser.add_argument("--old-exe", required=True, help="旧版 desklink.exe")
    parser.add_argument("--old-version", required=True, help="旧版的版本号")
    parser.add_argument("--new-exe", required=True, help="新版 desklink.exe")
    parser.add_argument("--new-version", required=True, help="新版的版本号")
    parser.add_argument("--helper", required=True, help="tailnet-helper.exe")
    parser.add_argument("--key", required=True, help="测试用的更新签名私钥，不要用正式私钥")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as name:
        check = UpdateCheck(args, Path(name))
        handler = functools.partial(QuietHandler, directory=str(check.served))
        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        forward = f"127.0.0.1:{PORT}:127.0.0.1:{server.server_port}"
        options = ["-o", "BatchMode=yes", "-o", "ExitOnForwardFailure=yes"]
        with subprocess.Popen(["ssh", "-N", *options, "-R", forward, args.ssh], stdin=subprocess.DEVNULL) as tunnel:
            try:
                check.run()
            finally:
                tunnel.terminate()
                server.shutdown()
    for failure in check.failures:
        print(f"[ERROR] {failure}")
    if check.failures:
        return 1

    print("[OK] 全部通过")
    return 0


if __name__ == "__main__":
    sys.exit(main())
