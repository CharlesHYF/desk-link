# -*- coding: utf-8 -*-
"""
在 Windows 测试虚拟机里检查防窥、防窥效果、程序被强制结束、接管、远程锁屏、重启和关机
创建日期：2026-12-24
修改日期：2026-12-24

检查会锁屏、重启和关机，每次运行前虚拟机都要处在已登录的桌面，运行后用备份还原。
虚拟机要先打开 VNC，设置见 docs/modules/privacy-screen.md 的测试一节。
"""

import argparse
import json
import os
import re
import secrets
import socket
import struct
import subprocess
import sys
import tempfile
import time
import zlib
from pathlib import Path

import vm_compare
from vm_assist import AssistRun

VMRUN = "/Applications/VMware Fusion.app/Contents/Library/vmrun"

# 亮度超过这个值的字节算亮，遮罩上的设备名只占很小一部分。
BRIGHT_LEVEL = 40
MAX_COVERED_SHARE = 0.03
MIN_PICTURE_SHARE = 0.1

# 三种动态防窥效果，画面里亮的部分至少有这么多，占用的处理器不超过单个核心的这个比例。
ANIMATED_LOOKS = ("code-rain", "starfield", "aurora")
MIN_ART_SHARE = 0.002
MAX_LOOK_CPU = 0.5
LOOK_SECONDS = 5

# 桌面没有变化时控制端每秒最多收到几帧，时钟和光标仍会偶尔更新画面。
MAX_STILL_FPS = 5

# 强制结束后恢复在线的时限，单位秒。
RECOVERY_LIMIT = 15

# 强制结束后控制端重新接上会话的时限，单位秒。
RECONNECT_LIMIT = 30
RESTART_LIMIT = 180
SHUTDOWN_LIMIT = 90

# 在用户桌面上每 100 毫秒记一行：时间、鼠标位置、有没有遮罩窗口、有没有锁屏。
STATE_SCRIPT = r"""Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;

public static class HostState {
    delegate bool EnumProc(IntPtr window, IntPtr data);
    struct Point { public int X, Y; }
    [DllImport("user32.dll")] static extern bool EnumWindows(EnumProc callback, IntPtr data);
    [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr window);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr window, StringBuilder name, int size);
    [DllImport("user32.dll")] static extern bool GetCursorPos(out Point point);
    [DllImport("wtsapi32.dll")] static extern bool WTSQuerySessionInformationW(IntPtr server, int session, int kind, out IntPtr data, out int size);
    [DllImport("wtsapi32.dll")] static extern void WTSFreeMemory(IntPtr data);

    // 锁屏封面和用户桌面在同一个桌面对象上，只能问系统会话有没有锁。
    static bool IsLocked() {
        IntPtr data;
        int size;
        if (!WTSQuerySessionInformationW(IntPtr.Zero, -1, 25, out data, out size)) return false;
        bool isLocked = Marshal.ReadInt32(data, 16) == 0;
        WTSFreeMemory(data);
        return isLocked;
    }

    public static string Read() {
        bool isCovered = false;
        EnumWindows((window, data) => {
            var name = new StringBuilder(256);
            GetClassName(window, name, name.Capacity);
            isCovered |= IsWindowVisible(window) && name.ToString() == "DeskLinkPrivacyOverlay";
            return true;
        }, IntPtr.Zero);
        Point point;
        GetCursorPos(out point);
        return String.Format("{0} {1},{2} {3} {4}", DateTime.Now.ToString("HH:mm:ss.fff"), point.X, point.Y, isCovered ? "covered" : "open", IsLocked() ? "locked" : "desktop");
    }
}
'@
$until = (Get-Date).AddSeconds(150)
while ((Get-Date) -lt $until) {
  [HostState]::Read() | Add-Content "$HOME\rc-vmtest\state.txt"
  Start-Sleep -Milliseconds 100
}
"""

START_STATE = r"""$action = New-ScheduledTaskAction -Execute powershell.exe -Argument "-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File $HOME\rc-vmtest\state.ps1"
$user = New-ScheduledTaskPrincipal -UserId "$env:COMPUTERNAME\$env:USERNAME" -LogonType Interactive
Remove-Item "$HOME\rc-vmtest\state.txt" -EA 0
Register-ScheduledTask rc_state -Action $action -Principal $user -Force | Out-Null
Start-ScheduledTask rc_state
for ($i = 0; $i -lt 40 -and -not (Test-Path "$HOME\rc-vmtest\state.txt"); $i++) { Start-Sleep -Milliseconds 250 }
"STATE $(Test-Path "$HOME\rc-vmtest\state.txt")"
"""

# 在用户桌面上显示一种防窥效果 5 秒，记下它用了多少秒处理器时间。
LOOK_SCRIPT = r"""param([string]$Look)
$info = New-Object Diagnostics.ProcessStartInfo "$env:ProgramFiles\rc-vmtest\desklink.exe", "privacy-overlay --look $Look"
$info.UseShellExecute = $false
$info.CreateNoWindow = $true
$info.RedirectStandardInput = $true
$cover = [Diagnostics.Process]::Start($info)
Start-Sleep 5
$cover.Refresh()
$seconds = $cover.TotalProcessorTime.TotalSeconds.ToString('F2', [Globalization.CultureInfo]::InvariantCulture)
$cover.StandardInput.WriteLine('QUIT')
"$Look $seconds" | Add-Content "$HOME\rc-vmtest\looks.txt"
"""

START_LOOK = r"""param([string]$Look)
$action = New-ScheduledTaskAction -Execute powershell.exe -Argument "-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File $HOME\rc-vmtest\look.ps1 $Look"
$user = New-ScheduledTaskPrincipal -UserId "$env:COMPUTERNAME\$env:USERNAME" -LogonType Interactive
Register-ScheduledTask rc_look -Action $action -Principal $user -Force | Out-Null
Start-ScheduledTask rc_look
"""

# 强制结束一个进程，等后台服务和主程序都是新的或没有受影响、并且能应答，输出用了多少秒。
KILL_SCRIPT = r"""param([string]$Kind)
$exe = "$env:ProgramFiles\rc-vmtest\desklink.exe"
function Find-Process([string]$Name) {
  Get-CimInstance Win32_Process -Filter "Name='desklink.exe'" | Where-Object { $_.CommandLine -like "*desklink.exe`" $Name --key*" }
}
$old = (Find-Process $Kind).ProcessId
$watch = [Diagnostics.Stopwatch]::StartNew()
Stop-Process -Id $old -Force
$isBack = $false
while (-not $isBack -and $watch.Elapsed.TotalSeconds -lt 40) {
  Start-Sleep -Milliseconds 200
  $new = (Find-Process $Kind).ProcessId
  $isBack = $new -and $new -ne $old -and (Get-Service DeskLink).Status -eq 'Running' -and (Find-Process helper) -and ((& $exe ctl version | Out-String) -like 'ok*')
}
$seconds = $watch.Elapsed.TotalSeconds.ToString('F1', [Globalization.CultureInfo]::InvariantCulture)
# 旧的主程序没有退出时会同时有两个。
"KILLED $old BACK $isBack SECONDS $seconds HELPERS $(@(Find-Process helper).Count)"
"""


class VncScreen:
    """
    从虚拟机的 VNC 读取屏幕，并发出本机键鼠
    """

    def __init__(self, address: str) -> None:
        host, port = address.split(":")
        self.stream = socket.create_connection((host, int(port)), timeout=10)
        self.read(12)
        self.stream.sendall(b"RFB 003.008\n")
        kinds = self.read(self.read(1)[0])
        if 1 not in kinds:
            raise vm_compare.StepError("虚拟机的 VNC 设了密码")

        self.stream.sendall(b"\x01")
        self.read(4)
        self.stream.sendall(b"\x01")
        self.width, self.height = struct.unpack(">HH", self.read(4))
        self.read(16)
        self.read(struct.unpack(">I", self.read(4))[0])
        # 每个像素 4 字节，依次是蓝、绿、红和空字节，只要求不压缩的画面。
        self.stream.sendall(struct.pack(">BxxxBBBBHHHBBBxxx", 0, 32, 24, 0, 1, 255, 255, 255, 16, 8, 0))
        self.stream.sendall(struct.pack(">BxHi", 2, 1, 0))

    def read(self, size: int) -> bytes:
        """
        读满指定的字节数
        """
        data = bytearray()
        while len(data) < size:
            part = self.stream.recv(size - len(data))
            if not part:
                raise vm_compare.StepError("虚拟机的 VNC 断开了")
            data += part
        return bytes(data)

    def capture(self, path: Path) -> float:
        """
        截取整个屏幕存成 PNG，返回亮的部分所占的比例
        """
        self.stream.sendall(struct.pack(">BBHHHH", 3, 0, 0, 0, self.width, self.height))
        picture = bytearray(self.width * self.height * 4)
        left = self.width * self.height
        while left > 0:
            if self.read(1)[0] != 0:
                raise vm_compare.StepError("虚拟机的 VNC 发来了没有要求的内容")

            for _ in range(struct.unpack(">xH", self.read(3))[0]):
                x, y, width, height, _ = struct.unpack(">HHHHi", self.read(12))
                for row in range(height):
                    start = ((y + row) * self.width + x) * 4
                    picture[start : start + width * 4] = self.read(width * 4)
                left -= width * height

        save_png(path, self.width, self.height, bytes(picture))
        return measure_brightness(bytes(picture), 4)

    def move(self, x: int, y: int) -> None:
        """
        移动本机鼠标
        """
        self.stream.sendall(struct.pack(">BBHH", 5, 0, x, y))

    def press(self, key: int) -> None:
        """
        按一下本机键盘上的键
        """
        for is_down in (1, 0):
            self.stream.sendall(struct.pack(">BBxxI", 4, is_down, key))
            time.sleep(0.05)


def measure_brightness(pixels: bytes, pixel_size: int) -> float:
    """
    计算亮的颜色字节所占的比例，每个像素 3 或 4 字节，第 4 个字节总是 0
    """
    table = bytearray(256)
    for level in range(BRIGHT_LEVEL, 256):
        table[level] = 1
    return pixels.translate(bytes(table)).count(1) / max(1, len(pixels) // pixel_size * 3)


def save_png(path: Path, width: int, height: int, pixels: bytes) -> None:
    """
    把蓝绿红排列的像素存成 PNG
    """
    colors = bytearray(width * height * 3)
    for target, source in ((0, 2), (1, 1), (2, 0)):
        colors[target::3] = pixels[source::4]

    lines = bytearray()
    for row in range(height):
        lines += b"\x00" + colors[row * width * 3 : (row + 1) * width * 3]

    body = b"\x89PNG\r\n\x1a\n"
    header = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)
    for kind, data in ((b"IHDR", header), (b"IDAT", zlib.compress(bytes(lines))), (b"IEND", b"")):
        body += struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    path.write_bytes(body)


class HostRun(AssistRun):
    """
    一台配对过的 Mac 和一台没有配对过的 Mac 控制虚拟机
    """

    def __init__(self, args: argparse.Namespace, sockets: Path) -> None:
        super().__init__(args)
        self.vmx: str = args.vmx
        self.vnc_address: str = args.vnc
        self.sockets = sockets
        self.shots = 0
        self.last_shot = Path()

    def use(self, home: Path) -> None:
        """
        换一台 Mac，两台的节点各用各的套接字目录
        """
        self.home = home
        folder = self.sockets / home.name
        folder.mkdir(exist_ok=True)
        os.environ["TMPDIR"] = f"{folder}/"

    def start_node(self, home: Path) -> subprocess.Popen[bytes]:
        """
        在后台运行一台 Mac 的节点
        """
        self.use(home)
        self.run_mac("set", "lan", "off")
        log = self.out / f"{home.name}-node.txt"
        with log.open("wb") as output:
            node = subprocess.Popen(
                [str(self.mac_bin), "host", "--no-lan"],
                env=dict(os.environ, HOME=str(home)),
                stdin=subprocess.DEVNULL,
                stdout=output,
                stderr=subprocess.STDOUT,
            )

        self.wait_for(log, "node: listening", 10)
        return node

    def look(self, name: str) -> float:
        """
        看一眼被控端屏幕，返回亮的部分所占的比例
        """
        self.shots += 1
        self.last_shot = self.out / f"{self.shots:02}-{name}.png"
        return VncScreen(self.vnc_address).capture(self.last_shot)

    def open_own_view(self, seconds: int, name: str) -> tuple[subprocess.Popen[bytes], Path, Path]:
        """
        用配对过的 Mac 打开会话并等到出画面
        """
        self.use(self.own_home)
        log = self.out / f"{name}.txt"
        script = self.out / f"{name}-script.txt"
        script.write_text("", encoding="utf-8")
        command = [str(self.mac_bin), "view", self.host_id, "--addr", self.address, "--no-public"]
        command += ["--seconds", str(seconds), "--name", "VM-test", "--script", str(script)]
        with log.open("wb") as output:
            viewer = subprocess.Popen(
                command,
                env=dict(os.environ, HOME=str(self.home)),
                stdin=subprocess.DEVNULL,
                stdout=output,
                stderr=subprocess.STDOUT,
            )

        try:
            self.wait_for(log, "first picture shown", 20)
        except vm_compare.StepError:
            viewer.terminate()
            raise
        return viewer, log, script

    def shoot(self, script: Path, name: str) -> float:
        """
        保存控制端看到的画面，返回亮的部分所占的比例
        """
        picture = self.out / f"{name}.bmp"
        picture.unlink(missing_ok=True)
        self.append(script, f"shot {picture}")
        for _ in range(50):
            time.sleep(0.1)
            if picture.exists():
                break

        time.sleep(0.3)
        return measure_brightness(picture.read_bytes(), 3) if picture.exists() else 0

    def read_states(self) -> list[list[str]]:
        """
        读取虚拟机里记下的状态，每行是时间、鼠标位置、遮罩和锁屏
        """
        rows: list[list[str]] = []
        for line in self.run_windows("type rc-vmtest\\state.txt").splitlines():
            fields = line.split()
            if len(fields) == 4:
                rows.append(fields)
        return rows

    def wait_state(self, column: int, value: str, seconds: float) -> bool:
        """
        等虚拟机进入指定状态
        """
        deadline = time.monotonic() + seconds
        while time.monotonic() < deadline:
            rows = self.read_states()
            if rows and rows[-1][column] == value:
                return True
            time.sleep(0.3)
        return False

    def prepare(self) -> None:
        """
        安装虚拟机端并开始记录状态
        """
        self.upload()
        self.own_home.mkdir(exist_ok=True)
        self.use(self.own_home)
        self.install()
        scripts = {
            "state.ps1": STATE_SCRIPT,
            "start_state.ps1": START_STATE,
            "kill.ps1": KILL_SCRIPT,
            "look.ps1": LOOK_SCRIPT,
            "start_look.ps1": START_LOOK,
        }
        for name, body in scripts.items():
            path = self.out / name
            path.write_text(body, encoding="utf-8-sig")
            target = f"{self.ssh_target}:rc-vmtest/"
            subprocess.run(["scp", "-q", "-o", "BatchMode=yes", str(path), target], check=True, timeout=30)

        text = self.run_script("start_state.ps1", timeout=40)
        self.expect("开始记录状态", "STATE True" in text, text.strip()[-80:])

    def start_privacy(self, seconds: int) -> subprocess.Popen[bytes]:
        """
        打开防窥后连接，检查屏幕变黑、本机鼠标不起作用、控制端画面正常
        """
        self.ask_windows("set", "privacy-screen", "1")
        before = self.look("before")
        self.expect("连接前屏幕正常", before > MIN_PICTURE_SHARE, f"亮的部分 {before:.1%}")
        viewer, _, script = self.open_own_view(seconds, "privacy")
        time.sleep(1.5)
        covered = self.look("covered")
        self.expect("被控端屏幕变黑", covered < MAX_COVERED_SHARE, f"亮的部分 {covered:.1%}")
        seen = self.shoot(script, "privacy-picture")
        self.expect("控制端画面正常", seen > MIN_PICTURE_SHARE, f"亮的部分 {seen:.1%}")
        start = self.read_states()[-1][1]
        screen = VncScreen(self.vnc_address)
        for step in range(20):
            screen.move(100 + step * 20, 100 + step * 15)
            time.sleep(0.03)
        time.sleep(0.5)
        after = self.read_states()[-1][1]
        self.expect("本机鼠标不起作用", start == after, f"{start} -> {after}")
        self.append(script, "move 0.25 0.25")
        time.sleep(0.8)
        moved = self.read_states()[-1][1]
        self.expect("控制端鼠标起作用", moved != after, f"{after} -> {moved}")
        return viewer

    def check_uncover(self, name: str, start: int = 0) -> None:
        """
        遮罩撤掉之前必须已经锁屏，只看第 start 次记录之后的状态
        """
        is_locked = self.wait_state(3, "locked", 90)
        self.expect(f"{name}后锁屏", is_locked)
        self.wait_state(2, "open", 10)
        time.sleep(0.5)
        rows = self.read_states()[start:]
        first = len(rows)
        for index, row in enumerate(rows):
            if row[2] == "covered":
                first = index
                break

        exposed: list[str] = []
        for row in rows[first:]:
            if row[2] == "open" and row[3] == "desktop":
                exposed.append(row[0])
        self.expect(
            f"{name}时桌面没有露出来",
            first < len(rows) and not exposed,
            f"{len(rows) - first} 次记录，露出 {len(exposed)} 次",
        )

    def check_privacy(self) -> None:
        """
        正常断开后先锁屏再撤遮罩，锁屏时还能连上
        """
        viewer = self.start_privacy(15)
        self.expect("会话正常结束", self.wait_exit(viewer, 25))
        self.check_uncover("断开")
        viewer, _, script = self.open_own_view(20, "locked")
        time.sleep(1)
        seen = self.shoot(script, "locked-picture")
        self.expect("锁屏时能看到画面", seen > MIN_PICTURE_SHARE, f"亮的部分 {seen:.1%}")
        self.close_view(viewer)

    def check_motion(self, name: str) -> None:
        """
        隔一会儿看两次被控端屏幕，检查有画面、画面在动
        """
        before = self.look(f"{name}-1")
        first = self.last_shot.read_bytes()
        time.sleep(0.5)
        after = self.look(f"{name}-2")
        self.expect(f"{name}有画面", min(before, after) > MIN_ART_SHARE, f"亮的部分 {before:.1%} {after:.1%}")
        self.expect(f"{name}在动", first != self.last_shot.read_bytes())

    def check_looks(self) -> None:
        """
        依次显示三种动态效果，再用其中一种检查真实的会话
        """
        for look in ANIMATED_LOOKS:
            self.run_script("start_look.ps1", look, timeout=40)
            self.expect(f"{look} 显示出来", self.wait_state(2, "covered", 10))
            time.sleep(1)
            self.check_motion(look)
            self.wait_state(2, "open", 10)

        time.sleep(1)
        for line in self.run_windows("type rc-vmtest\\looks.txt").splitlines():
            look, seconds = line.split()
            share = float(seconds) / LOOK_SECONDS
            self.expect(f"{look} 占用处理器", share < MAX_LOOK_CPU, f"单个核心的 {share:.0%}")

        self.ask_windows("set", "privacy-screen", "1")
        self.ask_windows("set", "privacy-look", ANIMATED_LOOKS[0])
        # 前面单独显示效果时桌面本来就会露出来，不能算进会话
        start = len(self.read_states())
        viewer, log, script = self.open_own_view(12, "look-session")
        time.sleep(1.5)
        self.check_motion("会话中的效果")
        seen = self.shoot(script, "look-picture")
        self.expect("控制端看到桌面", seen > MIN_PICTURE_SHARE, f"亮的部分 {seen:.1%}")
        self.expect("会话正常结束", self.wait_exit(viewer, 25))
        rate = self.read_still_rate(log)
        self.expect("桌面不动时不重复编码", 0 <= rate <= MAX_STILL_FPS, f"每秒 {rate} 帧")
        self.check_uncover("断开", start)

    @staticmethod
    def read_still_rate(log: Path) -> int:
        """
        会话后一半时间里每秒帧数的中位数，开头几秒在补清晰度所以不算，没有数据时返回 -1
        """
        text = log.read_text(encoding="utf-8", errors="replace")
        rates: list[int] = []
        for rate in re.findall(r"^ +\d+s +(\d+) fps", text, re.MULTILINE):
            rates.append(int(rate))
        later = sorted(rates[len(rates) // 2 :])
        return later[len(later) // 2] if later else -1

    def check_crash(self) -> None:
        """
        依次强制结束主程序和后台服务，检查先锁屏再撤遮罩、恢复在线的时间和会话自动重连
        """
        viewer = self.start_privacy(120)
        try:
            self.kill_process("主程序", "helper", 1)
            self.check_uncover("结束主程序")
            self.kill_process("后台服务", "service", 2)
        finally:
            self.close_view(viewer)

    def kill_process(self, name: str, kind: str, reconnects: int) -> None:
        """
        强制结束一个进程，会话应该在恢复后自己接上
        """
        started = time.monotonic()
        text = self.run_script("kill.ps1", kind, timeout=60)
        found = re.search(r"BACK True SECONDS ([\d.]+) HELPERS (\d+)", text)
        is_back = found is not None and float(found.group(1)) <= RECOVERY_LIMIT and found.group(2) == "1"
        self.expect(f"强制结束{name}后恢复在线", is_back, text.strip()[-120:])
        log = self.out / "privacy.txt"
        while time.monotonic() - started < RECONNECT_LIMIT:
            if log.read_text(encoding="utf-8", errors="replace").count("reconnected via") >= reconnects:
                break
            time.sleep(0.1)

        spent = time.monotonic() - started
        self.expect(f"强制结束{name}后会话自动接上", spent < RECONNECT_LIMIT, f"{spent:.1f} 秒")

    @staticmethod
    def wait_exit(viewer: subprocess.Popen[bytes], seconds: float) -> bool:
        """
        等会话窗口自己结束，没有结束就关掉它
        """
        try:
            viewer.wait(timeout=seconds)
        except subprocess.TimeoutExpired:
            viewer.terminate()
            return False
        return True

    def check_power(self) -> None:
        """
        接管、远程锁屏、重启后没人登录时连接、关机
        """
        password = f"Fixed{secrets.token_hex(4)}"
        self.ask_windows("save-password", password)
        self.ask_windows("set", "allow-password", "1")
        self.check_occupied(password)
        node = self.start_node(self.own_home)
        try:
            self.run_mac("ctl", "allow-device", self.host_id, "", self.address)
            answer = self.send_power("lock")
            self.expect("远程锁屏", not answer.startswith("err") and self.wait_state(3, "locked", 5), answer[:120])
            self.restart_windows()
        finally:
            node.terminate()
            node.wait(timeout=10)

        self.check_logon_screen(password)
        node = self.start_node(self.own_home)
        try:
            answer = self.send_power("shutdown")
            started = time.monotonic()
            while self.vmx in self.list_running() and time.monotonic() - started < SHUTDOWN_LIMIT:
                time.sleep(1)
            is_off = self.vmx not in self.list_running()
            self.expect("远程关机", is_off, f"{answer[:80]} {time.monotonic() - started:.0f} 秒")
        finally:
            node.terminate()
            node.wait(timeout=10)

    @staticmethod
    def list_running() -> str:
        """
        列出正在运行的虚拟机
        """
        return subprocess.run([VMRUN, "list"], check=True, capture_output=True, text=True, timeout=20).stdout

    def send_power(self, action: str) -> str:
        """
        让虚拟机锁屏、重启或关机，刚启动的节点要先等两边连上
        """
        answer = ""
        for _ in range(30):
            answer = self.ask_mac("admin-power", self.host_id, action)
            if "不在线" not in answer:
                break
            time.sleep(0.5)
        return answer

    def check_occupied(self, password: str) -> None:
        """
        自己的另一台设备直接接管，没有配对过的电脑连不进，也不知道是谁在控制
        """
        second = self.out / "second-home"
        second.mkdir(exist_ok=True)
        self.use(second)
        self.ask_windows("allow-device", self.run_mac("id").strip().split()[-1], "Second-Mac")
        first, first_log, _ = self.open_own_view(30, "first")
        self.use(second)
        log = self.out / "second.txt"
        with log.open("wb") as output:
            viewer = subprocess.Popen(
                [str(self.mac_bin), "view", self.host_id, "--addr", self.address, "--no-public", "--seconds", "25"],
                env=dict(os.environ, HOME=str(second)),
                stdin=subprocess.DEVNULL,
                stdout=output,
                stderr=subprocess.STDOUT,
            )

        self.wait_for(log, "first picture shown", 20)
        self.expect("自己的另一台设备能接管", self.wait_exit(first, 10))
        text = first_log.read_text(encoding="utf-8", errors="replace")
        self.expect("被接管的一方写明原因", "已被另一台设备接管" in text)
        guest = self.start_node(self.guest_home)
        try:
            self.visit(self.ask_windows("share-address"), password)
            other, other_log = self.open_view(5, "occupied.txt")
            self.wait_exit(other, 20)
            text = other_log.read_text(encoding="utf-8", errors="replace")
            is_refused = "对方正被别的设备控制" in text and "first picture shown" not in text
            self.expect("没有配对过的电脑连不进正被控制的电脑", is_refused, text.strip()[-100:])
        finally:
            guest.terminate()
            guest.wait(timeout=10)
        self.expect("接管的会话正常结束", self.wait_exit(viewer, 40))

    def restart_windows(self) -> None:
        """
        远程重启，等系统重新起来并且后台服务能应答
        """
        before = self.read_boot_time()
        answer = self.send_power("restart")
        self.expect("发出重启", not answer.startswith("err"), answer[:120])
        started = time.monotonic()
        now = before
        while time.monotonic() - started < RESTART_LIMIT:
            time.sleep(3)
            try:
                now = self.read_boot_time()
                if now and now != before:
                    break
            except subprocess.TimeoutExpired:
                continue
        self.expect("重启完成", bool(now) and now != before, f"{time.monotonic() - started:.0f} 秒")

    def read_boot_time(self) -> str:
        """
        读取系统的启动时间，还没起来时为空
        """
        text = self.run_windows(
            "powershell -NoProfile -Command \"'BOOT ' + (Get-CimInstance Win32_OperatingSystem).LastBootUpTime.Ticks\"",
            15,
        )
        found = re.search(r"BOOT (\d+)", text)
        return found.group(1) if found else ""

    def check_logon_screen(self, password: str) -> None:
        """
        没人登录时自己的设备能操作登录界面，没有配对过的电脑用固定密码能连
        """
        for _ in range(30):
            if self.ask_windows("version").startswith("ok"):
                break
            time.sleep(1)

        users = self.run_windows('tasklist /fi "imagename eq explorer.exe"')
        self.expect("没有人登录", "explorer.exe" not in users)
        viewer, _, script = self.open_own_view(10, "logon")
        time.sleep(1.5)
        seen = self.shoot(script, "logon-before")
        self.expect("登录界面有画面", seen > MIN_PICTURE_SHARE, f"亮的部分 {seen:.1%}")
        self.append(script, "keys 39")
        time.sleep(2.5)
        self.shoot(script, "logon-after")
        first, second = (self.out / "logon-before.bmp", self.out / "logon-after.bmp")
        self.expect("按键后登录界面有变化", first.read_bytes() != second.read_bytes())
        self.wait_exit(viewer, 20)
        guest = self.start_node(self.guest_home)
        try:
            viewer = self.check_session(
                "没人登录时用固定密码", self.ask_windows("share-address"), password, "logon-guest.txt", 10
            )
            self.wait_exit(viewer, 20)
        finally:
            guest.terminate()
            guest.wait(timeout=10)

    def run_check(self, name: str) -> list[str]:
        """
        执行一组检查，返回没有通过的项目
        """
        try:
            self.prepare()
            checks = {
                "privacy": self.check_privacy,
                "looks": self.check_looks,
                "crash": self.check_crash,
                "power": self.check_power,
            }
            checks[name]()
        except (vm_compare.StepError, subprocess.SubprocessError, OSError) as error:
            self.expect("检查中断", False, error)
        finally:
            if name != "power":
                self.save_logs()
                (self.out / "state.txt").write_text(self.run_windows("type rc-vmtest\\state.txt"), encoding="utf-8")
        return self.failed


def main() -> int:
    """
    解析参数并运行检查
    """
    parser = argparse.ArgumentParser(description="在 Windows 测试虚拟机里检查防窥、强制结束、远程锁屏、重启和关机")
    parser.add_argument("check", choices=("privacy", "looks", "crash", "power"), help="要做的一组检查")
    parser.add_argument("--ssh", required=True, help="虚拟机的 ssh 目标，例如 user@192.168.0.2")
    parser.add_argument("--vmx", required=True, help="虚拟机的 vmx 文件，用来判断是否关机")
    parser.add_argument("--vnc", default="127.0.0.1:5901", help="虚拟机的 VNC 地址")
    parser.add_argument("--win-exe", required=True, help="desklink.exe 的路径")
    parser.add_argument("--mac-bin", required=True, help="Mac 端程序的路径")
    parser.add_argument("--out", required=True, help="保存日志和截图的目录")
    args = parser.parse_args()
    args.label = f"host-{args.check}"
    # 套接字路径不能超过 104 字节，默认的临时目录太长。
    with tempfile.TemporaryDirectory(dir="/tmp") as folder:
        failed = HostRun(args, Path(folder)).run_check(args.check)
    print(json.dumps({"check": args.check, "failed": failed}, ensure_ascii=False))
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
