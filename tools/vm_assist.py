# -*- coding: utf-8 -*-
"""
在 Windows 测试虚拟机里检查验证码、固定密码和设备 ID 连接
创建日期：2026-12-23
修改日期：2026-12-25
"""

import argparse
import ipaddress
import json
import os
import re
import secrets
import subprocess
import sys
import time
from pathlib import Path

import vm_compare

# 从开始核对到出画面的时间上限，单位秒。
FIRST_FRAME_LIMIT = 20

# 改密码或关开关后，已有会话要在这么多秒内断开。
CUT_LIMIT = 3

# 格式正确但必然不对的验证码。
WRONG_CODE = "WRNG2345"

# 列出当前桌面上 DeskLink 自己的窗口类名，用来判断有没有弹窗和提示条。
WINDOWS_SCRIPT = r"""Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;

public static class TopWindows {
    delegate bool EnumProc(IntPtr window, IntPtr data);
    [DllImport("user32.dll")] static extern bool EnumWindows(EnumProc callback, IntPtr data);
    [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr window);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr window, StringBuilder name, int size);

    public static string List() {
        var found = new List<string>();
        EnumWindows((window, data) => {
            var name = new StringBuilder(256);
            GetClassName(window, name, name.Capacity);
            if (IsWindowVisible(window) && name.ToString().StartsWith("desklink")) found.Add(name.ToString());
            return true;
        }, IntPtr.Zero);
        return String.Join(",", found);
    }
}
'@
$until = (Get-Date).AddSeconds(@SECONDS@)
$seen = @{}
while ((Get-Date) -lt $until) {
  foreach ($name in [TopWindows]::List().Split(',')) { if ($name) { $seen[$name] = 1 } }
  ($seen.Keys | Sort-Object) -join ',' | Set-Content "$HOME\rc-vmtest\windows.txt"
  Start-Sleep -Milliseconds 100
}
"""

START_WATCH = r"""$action = New-ScheduledTaskAction -Execute powershell.exe -Argument "-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File $HOME\rc-vmtest\windows.ps1"
$user = New-ScheduledTaskPrincipal -UserId "$env:COMPUTERNAME\$env:USERNAME" -LogonType Interactive -RunLevel Highest
Remove-Item "$HOME\rc-vmtest\windows.txt" -EA 0
Register-ScheduledTask rc_windows -Action $action -Principal $user -Force | Out-Null
Start-ScheduledTask rc_windows
for ($i = 0; $i -lt 40 -and -not (Test-Path "$HOME\rc-vmtest\windows.txt"); $i++) { Start-Sleep -Milliseconds 250 }
Unregister-ScheduledTask rc_windows -Confirm:$false
"WATCH $(Test-Path "$HOME\rc-vmtest\windows.txt")"
"""

SEARCH_SCRIPT = r"""param([string]$Words)
$hits = 0
$files = @(Get-ChildItem "$env:APPDATA\com.charleshyf.desklink", "$env:ProgramData\com.charleshyf.desklink" -Recurse -File -EA 0)
$locked = 0
foreach ($file in $files) {
  try { $stream = [IO.File]::Open($file.FullName, 'Open', 'Read', 'ReadWrite, Delete') } catch { $locked++; $file.Name; continue }
  $text = (New-Object IO.StreamReader($stream)).ReadToEnd()
  $stream.Close()
  foreach ($word in $Words.Split(',')) { if ($text.IndexOf($word, [StringComparison]::OrdinalIgnoreCase) -ge 0) { $hits++; $file.Name } }
}
"FILES $($files.Count) LOCKED $locked HITS $hits"
"""


def find_addresses(text: str) -> list[str]:
    """
    找出文字里的 IP，不含本机回环和全零地址
    """
    # 颜色代码以字母结尾，先换掉，紧跟在后面的地址才不会被当成单词的一部分。
    plain = re.sub(r"\x1b\[[0-9;]*m", " ", text)
    # "relay::actor" 这样的模块名里也有 "::ac"，所以 IPv6 前后不能连着字母。
    pattern = r"\d+\.\d+\.\d+\.\d+|(?<![0-9A-Za-z_])[0-9A-Fa-f:]+:[0-9A-Fa-f:]+(?![0-9A-Za-z_])"
    found: list[str] = []
    for word in re.findall(pattern, plain):
        try:
            address = ipaddress.ip_address(word)
        except ValueError:
            continue

        if not address.is_loopback and not address.is_unspecified:
            found.append(word)

    return found


class AssistRun(vm_compare.VmRun):
    """
    用一台没有配对过的 Mac 控制虚拟机，另有一台配对过的 Mac 作对照
    """

    def __init__(self, args: argparse.Namespace) -> None:
        super().__init__(args)
        self.own_home = self.out / "own-home"
        self.guest_home = self.home
        self.secrets: list[str] = []
        self.failed: list[str] = []
        self.node: subprocess.Popen[bytes] | None = None

    def expect(self, name: str, is_ok: bool, detail: object = "") -> None:
        """
        打印并记录一项检查
        """
        print(f"{'[OK]' if is_ok else '[FAILED]'} {name} {detail}", flush=True)
        if not is_ok:
            self.failed.append(name)

    def ask_windows(self, *fields: str) -> str:
        """
        向虚拟机里的节点发一条请求
        """
        words = ""
        for field in fields:
            words += f' "{field}"'

        text = self.run_windows(f'chcp 65001 >nul & "%ProgramFiles%\\rc-vmtest\\{self.program}.exe" ctl{words}')
        return text.strip().removeprefix("ok\t")

    def ask_mac(self, *fields: str) -> str:
        """
        向 Mac 端的节点发一条请求
        """
        return self.run_mac("ctl", *fields, timeout=60).strip().removeprefix("ok\t")

    def read_assist(self) -> list[str]:
        """
        读取虚拟机里界面数据的协助一行：允许协助、验证码、设备 ID、固定密码开关、是否有密码、暂停秒数
        """
        for line in self.ask_windows("peek").splitlines():
            fields = line.split("\t")
            if fields[0] == "assist":
                return fields[1:]
        raise vm_compare.StepError("界面数据里没有协助信息")

    def wait_code(self, old: str) -> str:
        """
        等待出现和 `old` 不同的验证码
        """
        for _ in range(20):
            code = self.read_assist()[1]
            if code and code != old:
                self.secrets.append(code)
                return code
            time.sleep(0.5)
        return ""

    def visit(self, target: str, secret: str) -> str:
        """
        让没有配对过的 Mac 用密码核对一次，返回节点的答复
        """
        return self.ask_mac("visit", target, secret)

    def open_view(self, seconds: int, log_name: str) -> tuple[subprocess.Popen[bytes], Path]:
        """
        像首页那样启动会话窗口，会话密钥和证明从标准输入传入
        """
        dial = self.ask_mac("dial", self.host_id).split("\t")
        seed = secrets.token_bytes(32)
        proof = self.ask_mac("proof", self.public_key(seed))
        command = [str(self.mac_bin), "view", self.host_id, "--name", "VM-test", "--proof-stdin"]
        for address in dial[0].split(","):
            if address:
                command += ["--addr", address]

        command += ["--seconds", str(seconds)]
        log = self.out / log_name
        with log.open("wb") as output:
            viewer = subprocess.Popen(
                command,
                env=dict(os.environ, HOME=str(self.home)),
                stdin=subprocess.PIPE,
                stdout=output,
                stderr=subprocess.STDOUT,
            )

        assert viewer.stdin is not None
        viewer.stdin.write(f"{seed.hex()}\n{proof}\n".encode())
        viewer.stdin.close()
        return viewer, log

    @staticmethod
    def public_key(seed: bytes) -> str:
        """
        由 32 字节种子算出 ed25519 公钥
        """
        prefix = bytes.fromhex("302e020100300506032b657004220420")
        done = subprocess.run(
            ["/opt/homebrew/opt/openssl/bin/openssl", "pkey", "-inform", "DER", "-pubout", "-outform", "DER"],
            input=prefix + seed,
            capture_output=True,
            check=True,
            timeout=10,
        )
        return done.stdout[-32:].hex()

    def start_nodes(self) -> None:
        """
        安装虚拟机端，只允许对照用的 Mac，再启动没有配对过的 Mac 的节点
        """
        self.own_home.mkdir(exist_ok=True)
        self.home = self.own_home
        self.install()
        self.home = self.guest_home
        for name, body in (
            ("windows.ps1", WINDOWS_SCRIPT.replace("@SECONDS@", "60")),
            ("watch.ps1", START_WATCH),
            ("search.ps1", SEARCH_SCRIPT),
        ):
            path = self.out / name
            path.write_text(body, encoding="utf-8-sig")
            subprocess.run(
                ["scp", "-q", "-o", "BatchMode=yes", str(path), f"{self.ssh_target}:rc-vmtest/"], check=True, timeout=30
            )

        self.run_mac("set", "lan", "off")
        log = self.out / "guest_node.txt"
        with log.open("wb") as output:
            self.node = subprocess.Popen(
                [str(self.mac_bin), "host", "--no-lan"],
                env=dict(os.environ, HOME=str(self.guest_home)),
                stdin=subprocess.DEVNULL,
                stdout=output,
                stderr=subprocess.STDOUT,
            )

        self.wait_for(log, "node: listening", 10)

    def check_refusals(self) -> tuple[str, str]:
        """
        不输验证码和输错验证码都连不进，也没有弹窗，返回虚拟机地址和当前验证码
        """
        watch = self.run_script("watch.ps1", timeout=40)
        self.expect("开始记录窗口", "WATCH True" in watch, watch.strip()[-80:])
        code = self.wait_code("")
        address = self.ask_windows("share-address")
        viewer, log = self.open_view(8, "no_secret.txt")
        viewer.wait(timeout=30)
        text = log.read_text(encoding="utf-8", errors="replace")
        self.expect("不输验证码连不进", "first picture shown" not in text, text.strip().splitlines()[-1][:120])
        answer = self.visit(address, WRONG_CODE)
        self.expect("验证码错误连不进", "wrong-secret" in answer, answer[:120])
        return address, code

    def check_session(
        self, name: str, target: str, secret: str, log_name: str, seconds: int = 60
    ) -> subprocess.Popen[bytes]:
        """
        核对密码并打开会话，检查从开始到出画面的时间
        """
        started = time.monotonic()
        answer = self.visit(target, secret)
        checked = time.monotonic() - started
        self.expect(f"{name}核对通过", self.host_id in answer, f"{checked:.1f} 秒")
        viewer, log = self.open_view(seconds, log_name)
        self.wait_for(log, "first picture shown", FIRST_FRAME_LIMIT)
        total = time.monotonic() - started
        self.expect(f"{name}出画面", total <= FIRST_FRAME_LIMIT, f"{total:.1f} 秒")
        return viewer

    def close_view(self, viewer: subprocess.Popen[bytes]) -> None:
        """
        直接结束会话程序，被控端要等连接超时才知道
        """
        viewer.terminate()
        viewer.wait(timeout=10)

    def expect_cut(self, name: str, viewer: subprocess.Popen[bytes], log_name: str) -> None:
        """
        已有会话应该很快断开并且不再出画面
        """
        log = self.out / log_name
        started = time.monotonic()
        while time.monotonic() - started < CUT_LIMIT + 5:
            text = log.read_text(encoding="utf-8", errors="replace")
            if viewer.poll() is not None or re.search(
                r"closed by the host|@status (closed|ended|failed)|close code", text
            ):
                break
            time.sleep(0.1)

        spent = time.monotonic() - started
        self.expect(name, spent <= CUT_LIMIT, f"{spent:.1f} 秒")
        if viewer.poll() is None:
            self.close_view(viewer)

    def check_code(self, address: str, code: str) -> None:
        """
        用验证码协助一次，结束后旧验证码失效
        """
        viewer = self.check_session("用地址和验证码", address, code, "code.txt", 12)
        time.sleep(3)
        shown = self.run_windows("type rc-vmtest\\windows.txt").strip()
        self.expect("没有弹窗询问", "desklink-consent" not in shown, shown)
        self.expect("屏幕上方有提示条", "desklink-bar" in shown, shown)
        self.expect("协助期间验证码不变", self.read_assist()[1] == code)
        viewer.wait(timeout=30)
        fresh = self.wait_code(code)
        self.expect("协助结束后换验证码", bool(fresh))
        answer = self.visit(address, code)
        self.expect("旧验证码失效", "wrong-secret" in answer, answer[:120])

    def check_password(self, address: str) -> None:
        """
        固定密码可以连，改密码或关开关后立即断开
        """
        first, second = (f"Fixed{secrets.token_hex(4)}", f"Other{secrets.token_hex(4)}")
        self.secrets += [first, second]
        answer = self.ask_windows("save-password", first)
        self.expect("保存固定密码", not answer.startswith("err"), answer)
        self.ask_windows("set", "allow-password", "1")
        device_id = self.read_assist()[2]
        viewer = self.check_session("用设备 ID 和固定密码", device_id, first, "password.txt")
        self.ask_windows("save-password", second)
        self.expect_cut("改密码后旧会话断开", viewer, "password.txt")
        answer = self.visit(address, first)
        self.expect("旧密码失效", "wrong-secret" in answer, answer[:120])
        viewer = self.check_session("用地址和新密码", address, second, "password2.txt")
        self.ask_windows("set", "allow-password", "0")
        self.expect_cut("关掉固定密码后会话断开", viewer, "password2.txt")
        code = self.wait_code("")
        viewer = self.check_session("用设备 ID 和验证码", device_id, code, "code2.txt")
        self.ask_windows("set", "allow-assist", "0")
        self.expect_cut("关掉允许协助后会话断开", viewer, "code2.txt")
        answer = self.visit(address, code)
        self.expect("关掉后连不进", self.host_id not in answer, answer[:120])
        self.ask_windows("set", "allow-assist", "1")

    def check_lock(self, address: str) -> None:
        """
        连续输错后暂停，输对也连不上，配对过的电脑照常能连
        """
        self.wait_code("")
        for _ in range(8):
            answer = self.visit(address, WRONG_CODE)
            if "wrong-secret" not in answer:
                break

        code = self.wait_code("")
        answer = self.visit(address, code)
        paused = self.read_assist()[5]
        self.expect(
            "连续输错后输对也连不上",
            self.host_id not in answer and int(paused) > 500,
            f"{answer[:80]}，还剩 {paused} 秒",
        )
        self.home = self.own_home
        done = self.run_mac("view", self.host_id, "--addr", self.address, "--no-public", "--seconds", "5", timeout=40)
        self.home = self.guest_home
        self.expect("配对过的电脑不受影响", "first picture shown" in done)

    def check_logs(self) -> None:
        """
        两端保存的文件里都不能有验证码和密码
        """
        text = self.run_script("search.ps1", ",".join(self.secrets), timeout=60)
        self.expect("虚拟机端文件里没有密码", "HITS 0" in text and "FILES 0" not in text, text.strip()[-200:])
        hits: list[str] = []
        for path in [*self.guest_home.rglob("*"), *self.out.glob("*.txt")]:
            if path.is_file():
                body = path.read_bytes().lower()
                for secret in self.secrets:
                    if secret.lower().encode() in body:
                        hits.append(path.name)

        self.expect("Mac 端文件里没有密码", not hits, hits)

    def save_logs(self) -> None:
        """
        卸载前把虚拟机端的日志取回来，检查失败时要看
        """
        for name in ("helper.log", "helper.old.log", "service.log"):
            text = self.run_windows(f'chcp 65001 >nul & type "%APPDATA%\\{self.data_name}\\{name}" 2>nul')
            if text:
                (self.out / f"host_{name}").write_text(text, encoding="utf-8")

    def check_addresses(self) -> None:
        """
        两端的日志里都不能有 IP，本机回环和全零地址除外
        """
        logs = [*self.out.glob("host_*.log"), *self.out.glob("*.txt")]
        found: list[str] = []
        for path in logs:
            for address in find_addresses(path.read_text(encoding="utf-8", errors="replace")):
                found.append(f"{path.name}: {address}")

        names = [path.name for path in logs]
        is_complete = "host_helper.log" in names and "guest_node.txt" in names
        self.expect("日志里没有 IP", is_complete and not found, found[:5] or names)

    def run(self) -> dict[str, object]:
        """
        执行全部检查，无论成败都卸载
        """
        self.upload()
        try:
            self.start_nodes()
            address, code = self.check_refusals()
            self.check_code(address, code)
            self.check_password(address)
            self.check_lock(address)
            self.check_logs()
        except (vm_compare.StepError, subprocess.SubprocessError, OSError) as error:
            self.expect("检查中断", False, error)
        finally:
            if self.node is not None:
                self.node.terminate()
                self.node.wait(timeout=10)

            self.save_logs()
            self.check_addresses()
            self.remove()
            self.expect("卸载无残留", bool(self.result["clean_uninstall"]), self.result.get("left", ""))

        self.result["failed"] = self.failed
        return self.result


def main() -> int:
    """
    解析参数并运行检查
    """
    parser = argparse.ArgumentParser(description="在 Windows 测试虚拟机里检查验证码、固定密码和设备 ID 连接")
    parser.add_argument("--ssh", required=True, help="虚拟机的 ssh 目标，例如 user@192.168.0.2")
    parser.add_argument("--win-exe", required=True, help="desklink.exe 的路径")
    parser.add_argument("--mac-bin", required=True, help="Mac 端程序的路径")
    parser.add_argument("--label", default="assist", help="结果目录名")
    parser.add_argument("--out", required=True, help="保存日志的目录")
    args = parser.parse_args()
    with vm_compare.separate_sockets():
        result = AssistRun(args).run()
    print(json.dumps(result, ensure_ascii=False))
    return 1 if result["failed"] else 0


if __name__ == "__main__":
    sys.exit(main())
