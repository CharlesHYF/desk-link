# -*- coding: utf-8 -*-
"""
在 Windows 测试虚拟机里实跑一个版本并和另一个版本对比
创建日期：2026-12-23
修改日期：2026-12-24
"""

import argparse
import contextlib
import csv
import hashlib
import json
import os
import re
import secrets
import statistics
import subprocess
import sys
import tempfile
import time
from collections.abc import Iterator
from pathlib import Path

# 程序文件名对应的服务名、数据目录名、端口和防火墙规则名，改名前后的两个版本都要能测。
PRODUCTS = {
    "remote-control": ("remote-control", "remote-control", 47820, "remote-control*"),
    "desklink": ("DeskLink", "com.charleshyf.desklink", 47830, "DeskLink Host*"),
}

# 会话总时长，单位秒。
SESSION_SECONDS = 30

# 计算帧率时取结束前这么多秒，此时键鼠测试已经完成，只剩动画。
MEASURE_SECONDS = 12

# 来回传送的测试文件大小，单位字节。
COPY_BYTES = 5_000_000

# 新版本帧率比旧版本低超过这个比例就判为不通过。
MAX_FPS_DROP = 0.05

# 鼠标落点误差上限，单位为画面尺寸的百分比。
MAX_POINTER_ERROR = 0.5

# 依次敲入 a b c 1 2 3 的键盘扫描码与期望文字。
TYPED_SCANS = ["1e", "30", "2e", "02", "03", "04"]
TYPED_TEXT = "abc123"

# 测试窗口里输入框中心在 1024x768 画面中的位置，按比例表示。
TEXT_BOX_POSITION = "0.3613 0.2409"

INSTALL_SCRIPT = r"""param([string]$MacId)
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$dir = "$env:ProgramFiles\rc-vmtest"
$exe = "$dir\@PROGRAM@.exe"
if ((Get-Service @SERVICE@ -EA 0) -or (Test-Path "$env:APPDATA\@DATA@")) {
  'BUSY'
  exit 1
}
New-Item $dir -ItemType Directory -Force | Out-Null
Copy-Item "$HOME\rc-vmtest\@PROGRAM@.exe" $exe -Force
& $exe install-service --allow $MacId | Out-String
"INSTALL_EXIT $LASTEXITCODE"
if ('@PROGRAM@' -eq 'desklink') { & $exe set allow-commands on | Out-Null }
for ($i = 0; $i -lt 20; $i++) {
  if (Get-NetUDPEndpoint -LocalPort @PORT@ -EA 0) { break }
  Start-Sleep -Milliseconds 500
}
& $exe service-status | Out-String
"""

REMOVE_SCRIPT = r"""[Console]::OutputEncoding = [Text.Encoding]::UTF8
$dir = "$env:ProgramFiles\rc-vmtest"
$exe = "$dir\@PROGRAM@.exe"
Get-Process @PROGRAM@ -EA 0 | Where-Object { $_.Path -eq $exe -and $_.SessionId -ne 0 } | Stop-Process -Force
if (Test-Path $exe) { & $exe uninstall-service | Out-Null }
Start-Sleep 2
Get-NetFirewallApplicationFilter -Program $exe -EA 0 | Get-NetFirewallRule | Remove-NetFirewallRule
Remove-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name '@DATA@*' -EA 0
Remove-Item $dir, "$env:APPDATA\@DATA@", "$HOME\rc-vmtest" -Recurse -Force -EA 0
$left = @()
if (Get-Service @SERVICE@ -EA 0) { $left += 'service' }
if (Get-Process @PROGRAM@ -EA 0) { $left += 'process' }
if (Get-NetFirewallRule -DisplayName '@RULE@' -EA 0) { $left += 'firewall' }
if (Test-Path $dir) { $left += 'program' }
if (Test-Path "$env:APPDATA\@DATA@") { $left += 'data' }
"LEFT [$($left -join ',')]"
"""

TASK_SCRIPT = r"""$action = New-ScheduledTaskAction -Execute powershell.exe -Argument "-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File $HOME\rc-vmtest\window.ps1"
$user = New-ScheduledTaskPrincipal -UserId "$env:COMPUTERNAME\$env:USERNAME" -LogonType Interactive -RunLevel Highest
Register-ScheduledTask rc_vmtest -Action $action -Principal $user -Force | Out-Null
Start-ScheduledTask rc_vmtest
for ($i = 0; $i -lt 30 -and -not (Test-Path "$HOME\rc-vmtest\typed.txt"); $i++) { Start-Sleep -Milliseconds 500 }
Unregister-ScheduledTask rc_vmtest -Confirm:$false
"WINDOW $(Test-Path "$HOME\rc-vmtest\typed.txt")"
"""

WINDOW_SCRIPT = r"""Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type -ReferencedAssemblies System.Windows.Forms, System.Drawing -TypeDefinition @'
using System;
using System.Drawing;
using System.IO;
using System.Windows.Forms;

public class MotionForm : Form {
    readonly TextBox input = new TextBox();
    readonly string output;
    int step;

    public MotionForm(string path, int seconds) {
        output = path;
        FormBorderStyle = FormBorderStyle.None;
        StartPosition = FormStartPosition.Manual;
        Location = new Point(200, 150);
        Size = new Size(640, 480);
        TopMost = true;
        DoubleBuffered = true;
        input.Location = new Point(20, 20);
        input.Width = 300;
        input.Font = new Font("Consolas", 14);
        input.ImeMode = ImeMode.Disable;
        Controls.Add(input);
        var frame = new Timer { Interval = 1 };
        frame.Tick += (s, e) => { step++; Invalidate(); };
        frame.Start();
        var save = new Timer { Interval = 300 };
        // 杀毒软件或检查脚本正在读文件时会写入失败，下一次再写
        save.Tick += (s, e) => { try { File.WriteAllText(output, input.Text); } catch (IOException) { } };
        save.Start();
        var end = new Timer { Interval = seconds * 1000 };
        end.Tick += (s, e) => Close();
        end.Start();
    }

    protected override void OnPaint(PaintEventArgs e) {
        for (int i = 0; i < 12; i++) {
            int x = (step * (3 + i) + i * 53) % 640;
            using (var brush = new SolidBrush(Color.FromArgb((i * 20 + step) % 256, (i * 45) % 256, (255 - step % 256)))) {
                e.Graphics.FillRectangle(brush, x, 80 + i * 32, 90, 26);
            }
        }
        e.Graphics.DrawString("frame " + step, Font, Brushes.Black, 400, 24);
    }
}
'@
[System.Windows.Forms.Application]::Run((New-Object MotionForm "$HOME\rc-vmtest\typed.txt", 75))
"""


class StepError(Exception):
    """
    测试环境或产品步骤没有完成，无法继续
    """


class VmRun:
    """
    在虚拟机里安装、测试并卸载一个版本
    """

    def __init__(self, args: argparse.Namespace) -> None:
        self.ssh_target: str = args.ssh
        self.win_exe = Path(args.win_exe).resolve()
        self.mac_bin = Path(args.mac_bin).resolve()
        self.out = Path(args.out).resolve() / args.label
        self.home = self.out / "home"
        self.program = self.win_exe.stem
        if self.program not in PRODUCTS:
            raise SystemExit(f"[ERROR] 程序文件名只能是 {'、'.join(PRODUCTS)}.exe")

        self.service, self.data_name, self.port, self.rule = PRODUCTS[self.program]
        self.address = f"{self.ssh_target.split('@')[-1]}:{self.port}"
        self.host_id = ""
        self.result: dict[str, object] = {"label": args.label}

    def run_mac(self, *command: str, timeout: int = 40) -> str:
        """
        在独立的用户目录下运行 Mac 端程序，避免读写用户自己的配置
        """
        env = dict(os.environ, HOME=str(self.home))
        done = subprocess.run(
            [str(self.mac_bin), *command],
            check=False,
            env=env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            timeout=timeout,
        )
        return done.stdout.decode("utf-8", "replace")

    def run_windows(self, command: str, timeout: int = 60) -> str:
        """
        通过 ssh 在虚拟机里运行命令并返回输出
        """
        done = subprocess.run(
            ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=6", self.ssh_target, command],
            check=False,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            timeout=timeout,
        )
        return done.stdout.decode("utf-8", "replace")

    def run_script(self, name: str, *arguments: str, timeout: int = 60) -> str:
        """
        运行已经传到虚拟机的 PowerShell 脚本
        """
        line = f"powershell -NoProfile -ExecutionPolicy Bypass -File rc-vmtest\\{name} {' '.join(arguments)}"
        return self.run_windows(line, timeout)

    def fill_names(self, body: str) -> str:
        """
        把脚本里的占位符换成这个版本使用的名称
        """
        for mark, value in (
            ("@PROGRAM@", self.program),
            ("@SERVICE@", self.service),
            ("@DATA@", self.data_name),
            ("@PORT@", str(self.port)),
            ("@RULE@", self.rule),
        ):
            body = body.replace(mark, value)
        return body

    def upload(self) -> None:
        """
        把程序和脚本传进虚拟机
        """
        self.out.mkdir(parents=True, exist_ok=True)
        self.home.mkdir(exist_ok=True)
        scripts = {
            "install.ps1": INSTALL_SCRIPT,
            "remove.ps1": REMOVE_SCRIPT,
            "task.ps1": TASK_SCRIPT,
            "window.ps1": WINDOW_SCRIPT,
        }
        sources: list[str] = []
        for name, body in scripts.items():
            path = self.out / name
            # Windows PowerShell 只有看到 BOM 才按 UTF-8 读取脚本
            path.write_text(self.fill_names(body), encoding="utf-8-sig")
            sources.append(str(path))

        self.run_windows("if not exist rc-vmtest mkdir rc-vmtest")
        executable = f"{self.ssh_target}:rc-vmtest/{self.program}.exe"
        subprocess.run(["scp", "-q", "-o", "BatchMode=yes", str(self.win_exe), executable], check=True, timeout=60)
        subprocess.run(
            ["scp", "-q", "-o", "BatchMode=yes", *sources, f"{self.ssh_target}:rc-vmtest/"], check=True, timeout=30
        )

    def install(self) -> None:
        """
        安装服务并取得被控端设备号
        """
        mac_id = self.run_mac("id").strip().split()[-1]
        text = self.run_script("install.ps1", mac_id, timeout=90)
        (self.out / "install.txt").write_text(text, encoding="utf-8")
        found = re.search(r"\b[0-9a-f]{64}\b", text.replace(mac_id, ""))
        if "INSTALL_EXIT 0" not in text or not found:
            raise StepError(f"安装服务没有成功，见 {self.out / 'install.txt'}")

        self.host_id = found.group(0)
        self.result["install"] = True

    def check_relays(self) -> None:
        """
        记录被控端到公共节点的最快延迟，连不上时为空
        """
        text = self.run_windows(f'chcp 65001 >nul & "%ProgramFiles%\\rc-vmtest\\{self.program}.exe" doctor')
        (self.out / "doctor.txt").write_text(text, encoding="utf-8")
        found = re.search(r"best_qad_ms:Some\((\d+)\)", text) or re.search(
            r'best_https:Some\(\("[^"]+", (\d+)\)\)', text
        )
        self.result["relay_ms"] = int(found.group(1)) if found else None

    def run_session(self) -> None:
        """
        打开一次会话，测首帧、鼠标、键盘和有动画时的帧率
        """
        script = self.out / "script.txt"
        log = self.out / "session.txt"
        table = self.out / "session.csv"
        script.write_text("", encoding="utf-8")
        table.unlink(missing_ok=True)
        window = self.run_script("task.ps1")
        if "WINDOW True" not in window:
            raise StepError(f"测试窗口没有打开：{window.strip()}")

        command = [str(self.mac_bin), "view", self.host_id, "--addr", self.address, "--no-public"]
        command += ["--fps", "60", "--seconds", str(SESSION_SECONDS), "--name", "VM-test"]
        command += ["--csv", str(table), "--script", str(script)]
        env = dict(os.environ, HOME=str(self.home))
        with log.open("wb") as output:
            viewer = subprocess.Popen(
                command, env=env, stdin=subprocess.DEVNULL, stdout=output, stderr=subprocess.STDOUT
            )
            try:
                self.drive_session(script, log)
                viewer.wait(timeout=SESSION_SECONDS + 10)
            finally:
                if viewer.poll() is None:
                    viewer.terminate()

        self.read_session(log.read_text(encoding="utf-8", errors="replace"), table)
        typed = self.run_windows("type rc-vmtest\\typed.txt").strip()
        self.result["keyboard"] = typed == TYPED_TEXT
        self.result["typed"] = typed

    def drive_session(self, script: Path, log: Path) -> None:
        """
        首帧出现后依次执行鼠标落点测试、点击输入框和打字
        """
        self.wait_for(log, "first picture shown", 15)
        self.append(script, "probe")
        self.wait_for(log, "probe worst error", 10)
        self.append(script, f"click {TEXT_BOX_POSITION}")
        time.sleep(0.5)
        for scan in TYPED_SCANS:
            self.append(script, f"keys {scan}")
            time.sleep(0.15)
        self.append(script, f"shot {self.out / 'picture.bmp'}")

    @staticmethod
    def append(script: Path, line: str) -> None:
        """
        追加一行会话脚本
        """
        with script.open("a", encoding="utf-8") as output:
            output.write(f"{line}\n")

    @staticmethod
    def wait_for(log: Path, text: str, seconds: float) -> None:
        """
        等待会话日志出现指定文字
        """
        deadline = time.monotonic() + seconds
        while time.monotonic() < deadline:
            if text in log.read_text(encoding="utf-8", errors="replace"):
                return
            time.sleep(0.1)
        raise StepError(f"{seconds} 秒内没有等到 {text}，见 {log}")

    def read_session(self, text: str, table: Path) -> None:
        """
        从会话日志和逐秒数据里取出结果
        """
        first = re.search(r"viewer_total=(\d+) ms", text)
        pointer = re.search(r"probe worst error ([\d.]+)%", text)
        encoder = re.search(r"host encoder (.+)", text)
        self.result["first_frame_ms"] = int(first.group(1)) if first else None
        self.result["pointer_error_pct"] = float(pointer.group(1)) if pointer else None
        self.result["encoder"] = encoder.group(1).strip() if encoder else None

        with table.open(encoding="utf-8") as source:
            rows = list(csv.DictReader(source))
        rows = rows[-MEASURE_SECONDS - 1 : -1]
        for column in ("fps", "mbps", "encode_p50_ms", "decode_p50_ms", "total_est_ms", "max_gap_ms", "input_p50_ms"):
            values: list[float] = []
            for row in rows:
                values.append(float(row[column]))
            self.result[column] = round(statistics.median(values), 2) if values else None

    def check_copy(self) -> None:
        """
        来回传一个文件并核对内容，传文件要求 Mac 端有节点在运行
        """
        log = self.out / "mac_node.txt"
        self.run_mac("set", "lan", "off", "public", "off")
        env = dict(os.environ, HOME=str(self.home))
        with log.open("wb") as output:
            command = [str(self.mac_bin), "host", "--no-lan"]
            node = subprocess.Popen(command, env=env, stdin=subprocess.DEVNULL, stdout=output, stderr=subprocess.STDOUT)
            try:
                self.wait_for(log, "node: listening", 10)
                self.copy_both_ways()
            finally:
                node.terminate()
                node.wait(timeout=10)

    def copy_both_ways(self) -> None:
        """
        传到虚拟机再传回来，比较两份文件
        """
        source = self.out / "copy.bin"
        back = self.out / "copy_back.bin"
        back.unlink(missing_ok=True)
        source.write_bytes(secrets.token_bytes(COPY_BYTES))
        self.run_mac("ctl", "allow-device", self.host_id, "", self.address)
        text = self.run_mac("cp", str(source), f"{self.host_id}:rc-vmtest/copy.bin")
        text += self.run_mac("cp", f"{self.host_id}:rc-vmtest/copy.bin", str(back))
        (self.out / "copy.txt").write_text(text, encoding="utf-8")
        self.result["file_copy"] = back.exists() and self.digest(source) == self.digest(back)
        source.unlink()
        back.unlink(missing_ok=True)

    @staticmethod
    def digest(path: Path) -> str:
        """
        计算文件的 SHA-256
        """
        return hashlib.sha256(path.read_bytes()).hexdigest()

    def remove(self) -> None:
        """
        卸载并检查残留
        """
        text = self.run_script("remove.ps1", timeout=90)
        self.result["clean_uninstall"] = "LEFT []" in text
        if "LEFT []" not in text:
            self.result["left"] = text.strip()[-300:]

    def run(self) -> dict[str, object]:
        """
        执行全部步骤，无论成败都卸载
        """
        self.upload()
        try:
            self.install()
            self.check_relays()
            self.run_session()
            self.check_copy()
        except (StepError, subprocess.SubprocessError, OSError) as error:
            self.result["error"] = str(error)
        finally:
            self.remove()

        path = self.out / "result.json"
        path.write_text(json.dumps(self.result, ensure_ascii=False, indent=2), encoding="utf-8")
        return self.result


@contextlib.contextmanager
def separate_sockets() -> Iterator[None]:
    """
    让测试用的 Mac 程序用单独的套接字目录，否则命令会发给用户正在运行的 DeskLink，改掉对方的设置和设备列表。
    剪贴板也用单独的，避免覆盖用户复制的内容
    """
    os.environ["RC_TEST_PASTEBOARD"] = "desklink-vmtest"
    before = os.environ.get("TMPDIR")
    with tempfile.TemporaryDirectory(dir="/tmp") as folder:
        os.environ["TMPDIR"] = f"{folder}/"
        try:
            yield
        finally:
            if before is None:
                del os.environ["TMPDIR"]
            else:
                os.environ["TMPDIR"] = before


def find_failures(result: dict[str, object]) -> list[str]:
    """
    列出一次运行里没有通过的项目
    """
    failures: list[str] = []
    if "error" in result:
        failures.append(str(result["error"]))
    for key, name in (
        ("install", "安装服务"),
        ("keyboard", "键盘输入"),
        ("file_copy", "文件传输"),
        ("clean_uninstall", "卸载残留"),
    ):
        if result.get(key) is not True:
            failures.append(name)
    pointer = result.get("pointer_error_pct")
    if not isinstance(pointer, float) or pointer > MAX_POINTER_ERROR:
        failures.append("鼠标落点")
    if not result.get("fps"):
        failures.append("会话画面")
    return failures


def run_command(args: argparse.Namespace) -> int:
    """
    测试一个版本
    """
    with separate_sockets():
        result = VmRun(args).run()
    print(json.dumps(result, ensure_ascii=False, indent=2))
    failures = find_failures(result)
    print(f"[ERROR] 没有通过：{'、'.join(failures)}" if failures else "[OK] 全部通过")
    return 1 if failures else 0


def diff_command(args: argparse.Namespace) -> int:
    """
    对比两次结果，帧率取各自多次运行的中位数
    """
    medians: list[float] = []
    for paths in (args.old, args.new):
        values: list[float] = []
        for path in paths:
            result = json.loads(Path(path).read_text(encoding="utf-8"))
            values.append(float(result.get("fps") or 0))
        medians.append(statistics.median(values))

    old, new = medians
    if not old:
        print("[ERROR] 旧版本没有帧率数据")
        return 1

    drop = (old - new) / old
    print(f"旧版本 {old:.1f} 帧，新版本 {new:.1f} 帧，变化 {-drop:+.1%}")
    return 1 if drop > MAX_FPS_DROP else 0


def build_parser() -> argparse.ArgumentParser:
    """
    定义命令行参数
    """
    parser = argparse.ArgumentParser(description="在 Windows 测试虚拟机里实跑并对比版本")
    commands = parser.add_subparsers(required=True)
    run = commands.add_parser("run", help="安装、测试、卸载一个版本")
    run.add_argument("--ssh", required=True, help="虚拟机的 ssh 地址，例如 user@192.0.2.10")
    run.add_argument("--win-exe", required=True, help="要测的 Windows 程序")
    run.add_argument(
        "--mac-bin", required=True, help="要测的 Mac 程序，必须是 .app 里的那个文件，单独的可执行文件打不开会话窗口"
    )
    run.add_argument("--label", required=True, help="这次运行的名称，用作结果目录名")
    run.add_argument("--out", required=True, help="保存结果的目录")
    run.set_defaults(handler=run_command)
    diff = commands.add_parser("diff", help="对比两个版本的帧率")
    diff.add_argument("--old", nargs="+", required=True, help="旧版本的 result.json，可以多个")
    diff.add_argument("--new", nargs="+", required=True, help="新版本的 result.json，可以多个")
    diff.set_defaults(handler=diff_command)
    return parser


def main() -> int:
    """
    解析参数并执行子命令
    """
    args = build_parser().parse_args()
    return int(args.handler(args))


if __name__ == "__main__":
    sys.exit(main())
