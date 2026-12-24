# -*- coding: utf-8 -*-
"""
在 Windows 测试虚拟机里检查安装包：杀毒软件扫描、全新安装、覆盖安装、换安装位置和卸载
创建日期：2026-12-23
修改日期：2026-12-24
"""

import argparse
import json
import re
import subprocess
import sys
import tempfile
from pathlib import Path

# 虚拟机用户目录下的工作目录，检查完删除。
REMOTE_DIR = "desklink-setup-check"

DEFAULT_DIR = r"C:\Program Files\DeskLink"

# 换位置时用的文件夹，直接放在磁盘根目录下。
MOVED_DIR = r"C:\DeskLink"

# 普通用户能给它改名的文件夹，安装程序要拒绝。
UNSAFE_ROOT = r"C:\desklink-unsafe-check"

# 里面放有用户文件的文件夹，安装程序要拒绝。
USED_ROOT = r"C:\Program Files\desklink-used-check"

CHECK_SCRIPT = r"""param([string]$Step)
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$name = 'com.charleshyf.desklink'
$key = "HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\$name"
$moved = 'C:\DeskLink'
$unsafe = 'C:\desklink-unsafe-check'
$used = "$env:ProgramFiles\desklink-used-check"
$setup = "$HOME\desklink-setup-check\setup.exe"

function Start-Quiet([string]$path, [string]$arguments) {
  $watch = [Diagnostics.Stopwatch]::StartNew()
  $process = Start-Process $path -ArgumentList $arguments -PassThru
  $process | Wait-Process -Timeout 90
  # 卸载程序把自己复制到临时目录再运行，第一个进程很快就退出
  while ((Get-Process 'Un', 'Un_*' -EA 0) -and $watch.Elapsed.TotalSeconds -lt 90) { Start-Sleep -Milliseconds 200 }
  $process.ExitCode
  [math]::Round($watch.Elapsed.TotalSeconds, 1)
}

function Get-InstallDir {
  $location = (Get-ItemProperty $key -EA 0).InstallLocation
  if ($location) { $location } else { "$env:ProgramFiles\DeskLink" }
}

# 除了系统和管理员，还有谁能修改程序文件
function Get-Writers([string]$path) {
  $write = [Security.AccessControl.FileSystemRights]'WriteData, AppendData, Delete, ChangePermissions, TakeOwnership'
  $trusted = 'S-1-5-18', 'S-1-5-32-544', 'S-1-3-0', 'S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464'
  if (-not (Test-Path $path)) { return }
  foreach ($rule in (Get-Acl $path).GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])) {
    $canWrite = $rule.AccessControlType -eq 'Allow' -and ($rule.FileSystemRights -band $write)
    if ($canWrite -and $rule.IdentityReference.Value -notin $trusted) { $rule.IdentityReference.Value }
  }
}

function Get-State {
  $dir = Get-InstallDir
  $exe = "$dir\desklink.exe"
  $service = Get-CimInstance Win32_Service -Filter "Name='DeskLink'"
  $programs = @(Get-Process desklink, tailnet-helper -EA 0 | Where-Object { $_.Path -like "$dir\*" })
  $rules = @(Get-NetFirewallRule -DisplayName 'DeskLink Host' -EA 0 | Get-NetFirewallApplicationFilter | ForEach-Object { Split-Path $_.Program -Leaf })
  $device = ''
  if (Test-Path $exe) { $device = [regex]::Match((& $exe service-status | Out-String), 'device id ([0-9a-f]{64})').Groups[1].Value }
  @{
    service = "$($service.State) $($service.StartMode)"
    command = "$($service.PathName)"
    dir = $dir
    leftover = @("$env:ProgramFiles\DeskLink", $moved | Where-Object { $_ -ne $dir -and (Test-Path $_) })
    writers = @(Get-Writers $dir) + @(Get-Writers $exe)
    ruleDirs = @(Get-NetFirewallRule -DisplayName 'DeskLink Host' -EA 0 | Get-NetFirewallApplicationFilter | ForEach-Object { Split-Path $_.Program } | Sort-Object -Unique)
    sessions = @($programs | ForEach-Object { $_.SessionId } | Sort-Object -Unique)
    rules = @($rules | Sort-Object)
    version = "$((Get-ItemProperty $key -EA 0).DisplayVersion)"
    startMenu = Test-Path "$env:ProgramData\Microsoft\Windows\Start Menu\Programs\DeskLink.lnk"
    desktop = Test-Path "$env:PUBLIC\Desktop\DeskLink.lnk"
    files = @(Get-ChildItem $dir -EA 0 | ForEach-Object { $_.Name } | Sort-Object)
    data = Test-Path "$env:APPDATA\$name"
    device = $device
    autostart = "$((Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -EA 0).$name)"
    backup = Test-Path "HKLM:\Software\$name"
    listening = [bool](Get-NetUDPEndpoint -LocalPort 47830 -EA 0)
  }
}

$result = @{}
$dir = Get-InstallDir
$exe = "$dir\desklink.exe"
switch ($Step) {
  'install' { $result.exit, $result.seconds = Start-Quiet $setup '/S' }
  'move' { $result.exit, $result.seconds = Start-Quiet $setup "/S /D=$moved" }
  'move-used' {
    New-Item "$used\DeskLink" -ItemType Directory -Force | Out-Null
    Set-Content "$used\DeskLink\photo.txt" 'user file'
    $result.exit, $result.seconds = Start-Quiet $setup "/S /D=$used"
    $result.kept = Test-Path "$used\DeskLink\photo.txt"
  }
  'move-unsafe' {
    New-Item $unsafe -ItemType Directory -Force | Out-Null
    $result.exit, $result.seconds = Start-Quiet $setup "/S /D=$unsafe"
    $result.created = Test-Path "$unsafe\DeskLink"
  }
  'uninstall' { $result.exit, $result.seconds = Start-Quiet "$dir\uninstall.exe" '/S' }
  'uninstall-keep' { $result.exit, $result.seconds = Start-Quiet "$dir\uninstall.exe" '/S /KEEPDATA' }
  'lobby' {
    # 用户平时开着首页窗口，覆盖安装时要能关掉它
    $action = New-ScheduledTaskAction -Execute $exe
    $user = New-ScheduledTaskPrincipal -UserId "$env:COMPUTERNAME\$env:USERNAME" -LogonType Interactive
    Register-ScheduledTask desklink_check -Action $action -Principal $user -Force | Out-Null
    Start-ScheduledTask desklink_check
    Start-Sleep 7
    Unregister-ScheduledTask desklink_check -Confirm:$false
  }
}

Start-Sleep 2
$result.state = Get-State
$result | ConvertTo-Json -Depth 4 -Compress
"""


class InstallerCheck:
    """
    依次执行安装、覆盖安装和卸载，并核对每一步之后的系统状态
    """

    def __init__(self, ssh_target: str, setup: Path) -> None:
        self.ssh_target = ssh_target
        self.setup = setup
        self.failures: list[str] = []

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

    def upload(self) -> None:
        """
        传入安装包和检查脚本
        """
        self.run_windows(f"if not exist {REMOTE_DIR} mkdir {REMOTE_DIR}")
        with tempfile.TemporaryDirectory() as folder:
            script = Path(folder) / "check.ps1"
            # Windows PowerShell 只有看到 BOM 才按 UTF-8 读取脚本
            script.write_text(CHECK_SCRIPT, encoding="utf-8-sig")
            for source, name in ((self.setup, "setup.exe"), (script, "check.ps1")):
                target = f"{self.ssh_target}:{REMOTE_DIR}/{name}"
                subprocess.run(["scp", "-q", "-o", "BatchMode=yes", str(source), target], check=True, timeout=120)

    def scan(self) -> None:
        """
        用系统自带的杀毒软件扫描安装包，只看结果，不让它删除
        """
        program = r"%ProgramFiles%\Windows Defender\MpCmdRun.exe"
        file = rf"%USERPROFILE%\{REMOTE_DIR}\setup.exe"
        text = self.run_windows(
            f'chcp 65001 >nul & "{program}" -Scan -ScanType 3 -File "{file}" -DisableRemediation', 90
        )
        found = re.search(r"Threat\s+: (.+)", text)
        result = "没有发现威胁" if "found no threats" in text else text.strip()[-200:]
        if found:
            result = found.group(1).strip()
        print(f"scan: {result}")
        self.expect("杀毒软件扫描", "结果", result, "没有发现威胁")

    def run_step(self, step: str) -> dict[str, object]:
        """
        执行一步并返回之后的系统状态
        """
        line = f"powershell -NoProfile -ExecutionPolicy Bypass -File {REMOTE_DIR}\\check.ps1 {step}"
        text = self.run_windows(line, 150)
        found = re.search(r"^\{.*\}\s*$", text, re.MULTILINE)
        if not found:
            raise RuntimeError(f"{step} 没有返回结果：{text.strip()[-600:]}")

        result: dict[str, object] = json.loads(found.group(0))
        print(f"{step}: {json.dumps(result, ensure_ascii=False)}")
        return result

    def expect(self, step: str, name: str, actual: object, expected: object) -> None:
        """
        核对一项结果，不一致时记录下来
        """
        if actual != expected:
            self.failures.append(f"{step}：{name} 应为 {expected}，实际是 {actual}")

    def check_installed(self, step: str, result: dict[str, object], folder: str = DEFAULT_DIR) -> str:
        """
        核对装好之后的状态并返回设备号
        """
        state = result["state"]
        assert isinstance(state, dict)
        if "exit" in result:
            self.expect(step, "退出码", result["exit"], 0)
        self.expect(step, "服务", state["service"], "Running Auto")
        self.expect(step, "安装位置", state["dir"], folder)
        self.expect(step, "服务的程序", folder.lower() in str(state["command"]).lower(), True)
        self.expect(step, "防火墙规则的位置", state["ruleDirs"], [folder])
        self.expect(step, "其他位置留下的文件夹", state["leftover"], [])
        self.expect(step, "普通用户能修改程序", state["writers"], [])
        self.expect(step, "防火墙规则", state["rules"], ["desklink.exe", "tailnet-helper.exe"])
        self.expect(step, "监听端口", state["listening"], True)
        self.expect(step, "开始菜单", state["startMenu"], True)
        self.expect(step, "桌面图标", state["desktop"], True)
        self.expect(step, "数据目录", state["data"], True)
        expected = ["LICENSE.txt", "desklink.exe", "tailnet-helper.exe", "uninstall.exe"]
        self.expect(step, "程序文件", sorted(state["files"]), sorted(expected))
        if "device.key" not in str(state["command"]) or "AppData\\Roaming" not in str(state["command"]):
            self.failures.append(f"{step}：服务没有使用当前用户的数据目录：{state['command']}")
        if not state["device"]:
            self.failures.append(f"{step}：读不到设备号")
        return str(state["device"])

    def check_removed(self, step: str, result: dict[str, object], has_data: bool) -> None:
        """
        核对卸载之后没有残留
        """
        state = result["state"]
        assert isinstance(state, dict)
        self.expect(step, "退出码", result["exit"], 0)
        self.expect(step, "服务", state["service"], " ")
        for name in ("sessions", "rules", "files", "leftover"):
            self.expect(step, name, state[name], [])
        for name in ("startMenu", "desktop", "backup", "listening"):
            self.expect(step, name, state[name], False)
        self.expect(step, "自启动项", state["autostart"], "")
        self.expect(step, "卸载项", state["version"], "")
        self.expect(step, "数据目录", state["data"], has_data)

    def run(self) -> None:
        """
        执行全部步骤
        """
        self.upload()
        self.scan()
        try:
            device = self.check_installed("全新安装", self.run_step("install"))
            opened = self.run_step("lobby")
            state = opened["state"]
            assert isinstance(state, dict)
            if not state["autostart"]:
                self.failures.append("打开首页：没有设置自启动")
            self.expect("覆盖安装", "设备号", self.check_installed("覆盖安装", self.run_step("install")), device)
            for name, step in (("换位置", "move"), ("换位置后更新", "install")):
                self.expect(name, "设备号", self.check_installed(name, self.run_step(step), MOVED_DIR), device)
                state = self.run_step("lobby")["state"]
                assert isinstance(state, dict)
                self.expect(name, "自启动的程序", MOVED_DIR.lower() in str(state["autostart"]).lower(), True)
            used = self.run_step("move-used")
            self.expect("位置里有其他文件", "退出码", used.pop("exit"), 8)
            self.expect("位置里有其他文件", "用户的文件", used["kept"], True)
            self.check_installed("位置里有其他文件", used, MOVED_DIR)
            unsafe = self.run_step("move-unsafe")
            self.expect("普通用户能改上级文件夹", "退出码", unsafe.pop("exit"), 8)
            self.expect("普通用户能改上级文件夹", "建了文件夹", unsafe["created"], False)
            self.check_installed("普通用户能改上级文件夹", unsafe, MOVED_DIR)
            self.check_removed("保留数据卸载", self.run_step("uninstall-keep"), True)
            self.expect("重新安装", "设备号", self.check_installed("重新安装", self.run_step("install")), device)
        finally:
            self.check_removed("卸载", self.run_step("uninstall"), False)
            self.run_windows(f'rmdir /s /q {REMOTE_DIR} & rmdir /s /q {UNSAFE_ROOT} & rmdir /s /q "{USED_ROOT}"')


def main() -> int:
    """
    解析参数并执行检查
    """
    parser = argparse.ArgumentParser(description="在 Windows 测试虚拟机里检查安装包")
    parser.add_argument("--ssh", required=True, help="虚拟机的 ssh 地址，例如 user@192.0.2.10")
    parser.add_argument("--setup", required=True, help="要检查的安装包")
    args = parser.parse_args()
    check = InstallerCheck(args.ssh, Path(args.setup).resolve())
    check.run()
    for failure in check.failures:
        print(f"[ERROR] {failure}")
    if check.failures:
        return 1

    print("[OK] 全部通过")
    return 0


if __name__ == "__main__":
    sys.exit(main())
