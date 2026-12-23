<#
测试 Windows 证据采集脚本的脱敏、时间窗口截取、构建信息读取与完整打包流程
创建日期：2026-12-12
修改日期：2026-12-12
#>
#Requires -Version 5.1
$ErrorActionPreference = 'Stop'

$ScriptPath = Join-Path $PSScriptRoot '..\collect-evidence-windows.ps1'
$CaseDir = Join-Path ([System.IO.Path]::GetTempPath()) ('desklink-evidence-test-' + [guid]::NewGuid().ToString('N'))
$script:FailureCount = 0

# 按本机时区换算 2026-12-11 15:43:40 的毫秒时间戳，Moonlight 日志文件名用它表示进程起点
$MoonlightStartMilliseconds = ([DateTimeOffset][datetime]'2026-12-11 15:43:40').ToUnixTimeMilliseconds()

. $ScriptPath

# 记录一条失败断言
function Write-Failure {
	param([string]$Message)

	Write-Host "  [FAIL] $Message"
	$script:FailureCount++
}

# 断言两个值相等
function Assert-Equal {
	param(
		$Actual,
		$Expected,
		[string]$Message
	)

	if ("$Actual" -ne "$Expected") {
		Write-Failure "$Message：期望 [$Expected]，实际 [$Actual]"
	}
}

# 断言文件包含固定文字
function Assert-Contains {
	param(
		[string]$Path,
		[string]$Text,
		[string]$Message
	)

	if (-not ([System.IO.File]::ReadAllText($Path, $Utf8NoBom).Contains($Text))) {
		Write-Failure "$Message：$Path 中没有 [$Text]"
	}
}

# 断言文件不含固定文字
function Assert-NotContains {
	param(
		[string]$Path,
		[string]$Text,
		[string]$Message
	)

	if ([System.IO.File]::ReadAllText($Path, $Utf8NoBom).Contains($Text)) {
		Write-Failure "$Message：$Path 中仍有 [$Text]"
	}
}

# 写出含配对参数、Sunshine 调试行、PEM 块、PIN、密钥串、邮箱与 IP 的样例日志，第 3 行用 CRLF 行尾
function Write-SampleLog {
	param([string]$Path)

	$sampleLines = @(
		'00:00:02 - Qt Info: Executing request: "http://[::1]:41989/pair?uniqueid=a2bf2351bd0a2bb0&uuid=4d3661a2a2f04a7e99655003cccf9dc8&devicename=roth&updateState=1&phrase=getservercert&salt=SALTSECRET01&clientcert=CLIENTCERTSECRET02"',

		'00:00:08 - Qt Info: Executing request: "http://[::1]:41989/pair?uniqueid=a2bf2351bd0a2bb0&uuid=957f8879&devicename=roth&updateState=1&clientchallenge=CHALLENGESECRET03"',

		"00:00:09 - Qt Info: Executing request: `"http://[::1]:41989/pair?uniqueid=a2bf2351bd0a2bb0&uuid=61af9155&devicename=roth&updateState=1&serverchallengeresp=RESPSECRET04`"`r",

		'00:00:10 - Qt Info: Executing request: "http://[::1]:41989/pair?uniqueid=a2bf2351bd0a2bb0&uuid=c98dec7e&devicename=roth&updateState=1&clientpairingsecret=PAIRSECRET05"',

		'[2026-12-11 15:44:16.747]: Debug: salt -- SALTSECRET06',

		'[2026-12-11 15:44:16.748]: Debug: <pairingsecret>PAIRSECRET07</pairingsecret><paired>1</paired>',

		'time=2026-12-11T15:44:17.000+08:00 level=INFO msg=launch args="pair 127.0.0.1:41989 --pin 4821" url="/launch?rikey=RIKEYSECRET09&rikeyid=12345678"',

		'-----BEGIN CERTIFICATE-----',

		'PEMBODYSECRET10',

		'PEMBODYSECRET11',

		'-----END CERTIFICATE----- trailing',

		'certificate=@ByteArray(-----BEGIN PRIVATE KEY-----\nINLINESECRET12\n-----END PRIVATE KEY-----\n)',

		'keep xsalt=KEEPVALUE13 and salt=***',

		'time=2026-12-11T15:44:18.000+08:00 level=INFO msg=login authkey=tskey-auth-kAbC123-SECRET14 node=nodekey:0123456789abcdef0123 user=alice@example.com',

		'time=2026-12-11T15:44:19.000+08:00 level=INFO msg=被控端端口转发已启动 tailnetAddress=100.84.117.73 peer=fd7a:115c:a1e0::1234 listen=[::]:47980 local=127.0.0.1:41989 code=654321 {"token": "TOKENSECRET15"}'
	)

	[System.IO.File]::WriteAllText($Path, (($sampleLines -join "`n") + "`n"), $Utf8NoBom)
}

# 用例：核心脱敏规则与 packages/core/redact 的测试向量一致
function Test-CoreRedactVectors {
	Write-Host '[case] 核心脱敏规则对齐 packages/core/redact'
	$vectors = @(
		@('login alice@example.com ok', 'login a***@example.com ok'),

		@('peer 100.64.1.23:47989 up', 'peer 100.64.1.x:47989 up'),

		@('addr fd7a:115c:a1e0::1234 up', 'addr fd7a:115c:a1e0::x up'),

		@('addr fd7a:115c:a1e0::1234: failed', 'addr fd7a:115c:a1e0::x: failed'),

		@('key tskey-auth-kAbC123-xyz789 end', 'key [已移除密钥] end'),

		@('node nodekey:0123456789abcdef0123 end', 'node [已移除密钥] end'),

		@('pair code=123456 done', 'pair code=*** done'),

		@('PIN=4321 Password=abc12345', 'PIN=*** Password=***'),

		@('{"password":"abc12345","name":"x"}', '{"password":"***","name":"x"}'),

		@('{"token": "abc"}', '{"token": "***"}'),

		@('secret="a b c" tail', 'secret="***" tail'),

		@('{"temporaryCode":"123456"}', '{"temporaryCode":"***"}'),

		@('credential=abc secret=def', 'credential=*** secret=***'),

		@('device work-mac connected', 'device work-mac connected'),

		@('listen 127.0.0.1:47980', 'listen 127.0.0.1:47980'),

		@('listen ::1', 'listen ::1'),

		@('at 12:30:45 done', 'at 12:30:45 done'),

		@('version 999.1.1.1', 'version 999.1.1.1')
	)

	foreach ($vector in $vectors) {
		Assert-Equal -Actual (Protect-CoreText -Line $vector[0]) -Expected $vector[1] -Message "输入 $($vector[0])"
	}
}

# 用例：配对参数、PEM、密钥串、邮箱与 IP 全部替换，标识与端口保留，行数不变且再次处理不再替换
function Test-ProtectLogFile {
	Write-Host '[case] Protect-LogFile'
	$samplePath = Join-Path $CaseDir 'sample.log'
	$outputPath = Join-Path $CaseDir 'sample.redacted.log'
	$secondPath = Join-Path $CaseDir 'sample.redacted.twice.log'

	Write-SampleLog -Path $samplePath
	$redaction = Protect-LogFile -SourcePath $samplePath -OutputPath $outputPath

	foreach ($secret in @('SALTSECRET01', 'CLIENTCERTSECRET02', 'CHALLENGESECRET03', 'RESPSECRET04', 'PAIRSECRET05', 'SALTSECRET06', 'PAIRSECRET07', '4821', 'RIKEYSECRET09', '12345678', 'PEMBODYSECRET10', 'PEMBODYSECRET11', 'INLINESECRET12', 'SECRET14', '0123456789abcdef', 'alice@', '100.84.117.73', 'a1e0::1234', '654321', 'TOKENSECRET15')) {
		Assert-NotContains -Path $outputPath -Text $secret -Message '敏感值已替换'
	}

	foreach ($kept in @('salt=***', 'clientcert=***', 'clientchallenge=***', 'serverchallengeresp=***', 'clientpairingsecret=***', 'salt -- ***', '<pairingsecret>***</pairingsecret>', '--pin ***', 'rikey=***&rikeyid=***', 'authkey=[已移除密钥]', 'a***@example.com', 'tailnetAddress=100.84.117.x', 'peer=fd7a:115c:a1e0::x', 'code=***', '"token": "***"')) {
		Assert-Contains -Path $outputPath -Text $kept -Message '参数名保留'
	}

	foreach ($kept in @('uniqueid=a2bf2351bd0a2bb0', 'uuid=4d3661a2a2f04a7e99655003cccf9dc8', 'phrase=getservercert', 'devicename=roth', '<paired>1</paired>', 'xsalt=KEEPVALUE13', ' trailing', 'certificate=@ByteArray([已移除 PEM]\n)', 'http://[::1]:41989', 'listen=[::]:47980', 'local=127.0.0.1:41989', '[2026-12-11 15:44:16.747]', 'time=2026-12-11T15:44:19.000+08:00')) {
		Assert-Contains -Path $outputPath -Text $kept -Message '非敏感内容保留'
	}

	$outputLines = Split-TextLines -Text ([System.IO.File]::ReadAllText($outputPath, $Utf8NoBom))
	Assert-Equal -Actual $outputLines.Count -Expected $redaction.lines -Message '行数不变'
	Assert-Equal -Actual $outputLines[2].EndsWith("`r`n") -Expected $true -Message 'CRLF 行尾保留'
	Assert-Equal -Actual $outputLines[8].TrimEnd("`n") -Expected $RedactedPem -Message 'PEM 正文逐行替换'
	Assert-Equal -Actual $redaction.replacements -Expected 19 -Message '替换次数'

	$secondRedaction = Protect-LogFile -SourcePath $outputPath -OutputPath $secondPath
	Assert-Equal -Actual $secondRedaction.replacements -Expected 0 -Message '再次处理不再替换'
	Assert-Equal -Actual ([System.IO.File]::ReadAllText($secondPath, $Utf8NoBom) -ceq [System.IO.File]::ReadAllText($outputPath, $Utf8NoBom)) -Expected $true -Message '再次处理后内容应不变'
}

# 用例：时段截取按行首时间判断，含两端边界，续行归入前一条，Moonlight 按相对时间换算
function Test-LogWindow {
	Write-Host '[case] Get-LogWindow'
	$sourcePath = Join-Path $CaseDir 'window.log'
	$outputPath = Join-Path $CaseDir 'window.out.log'
	$script:WindowStartText = '2026-12-11 15:43:40'
	$script:WindowEndText = '2026-12-11 15:46:40'

	$windowLines = @(
		'time=2026-12-11T15:43:39.999+08:00 level=INFO msg=before',

		'continuation of before',

		'time=2026-12-11T15:43:40.100+08:00 level=INFO msg=inside-first',

		'continuation of inside',

		'[2026-12-11 15:46:40.999]: Info: inside-last',

		'[2026-12-11 15:46:41.000]: Info: after',

		'continuation of after'
	)
	[System.IO.File]::WriteAllText($sourcePath, (($windowLines -join "`n") + "`n"), $Utf8NoBom)

	$summary = Get-LogWindow -SourcePath $sourcePath -OutputPath $outputPath -MoonlightBase $null
	Assert-Equal -Actual $summary.records -Expected 2 -Message '时段记录数'
	Assert-Equal -Actual $summary.lines -Expected 3 -Message '时段行数'
	Assert-Equal -Actual $summary.first_record -Expected '2026-12-11 15:43:40' -Message '首条时间'
	Assert-Equal -Actual $summary.last_record -Expected '2026-12-11 15:46:40' -Message '末条时间'
	Assert-Contains -Path $outputPath -Text 'continuation of inside' -Message '续行归入前一条'
	Assert-NotContains -Path $outputPath -Text 'continuation of before' -Message '时段前续行排除'
	Assert-NotContains -Path $outputPath -Text 'after' -Message '时段后记录排除'

	$moonlightLines = @(
		'00:00:00 - SDL Info (0): started',

		'00:00:05 - Qt Info: inside',

		'00:04:00 - Qt Info: after'
	)
	[System.IO.File]::WriteAllText($sourcePath, (($moonlightLines -join "`n") + "`n"), $Utf8NoBom)
	$moonlightBase = Get-MoonlightBaseTime -FileName "Moonlight-desklink-$MoonlightStartMilliseconds.log"
	$summary = Get-LogWindow -SourcePath $sourcePath -OutputPath $outputPath -MoonlightBase $moonlightBase
	Assert-Equal -Actual $summary.records -Expected 2 -Message 'Moonlight 时段记录数'
	Assert-NotContains -Path $outputPath -Text 'after' -Message 'Moonlight 时段后记录排除'
}

# 用例：从程序文件读取 Go 内嵌构建信息
function Test-GoBuildInfo {
	Write-Host '[case] Read-GoBuildInfo'
	$binaryPath = Join-Path $CaseDir 'fake.exe'
	$buildInfoText = "MZ`0`0path`tgithub.com/CharlesHYF/desk-link/apps/desktop/cmd/desklink`ndep`ttailscale.com`tv1.102.4`th1:abc=`nbuild`t-ldflags=`"-X github.com/CharlesHYF/desk-link/packages/core/version.Version=0.1.0-dev.20261211.gf4d70e5`"`nbuild`tvcs.revision=f4d70e52dda5f843f23d69230a6aa3163ba7570a`nbuild`tvcs.modified=false`n`0"
	[System.IO.File]::WriteAllBytes($binaryPath, [System.Text.Encoding]::GetEncoding(28591).GetBytes($buildInfoText))

	$buildInfo = Read-GoBuildInfo -Path $binaryPath
	Assert-Equal -Actual (Get-BuildInfoValue -Lines $buildInfo -Prefix 'core/version.Version=') -Expected '0.1.0-dev.20261211.gf4d70e5' -Message '构建版本'
	Assert-Equal -Actual (Get-BuildInfoValue -Lines $buildInfo -Prefix "build`tvcs.revision=") -Expected 'f4d70e52dda5f843f23d69230a6aa3163ba7570a' -Message '提交号'
	Assert-Equal -Actual (Get-BuildInfoValue -Lines $buildInfo -Prefix "build`tvcs.modified=") -Expected 'false' -Message '未提交改动标记'
	Assert-Equal -Actual (Get-BuildInfoValue -Lines $buildInfo -Prefix "dep`ttailscale.com`t") -Expected 'v1.102.4' -Message 'tailscale.com 版本'
}

# 用例：-Start 与 -Minutes 互斥，-Minutes 换算开始时间
function Test-WindowArguments {
	Write-Host '[case] 时间窗口参数'
	$script:Start = '2026-12-11 15:43:40'
	$script:End = '2026-12-11 15:46:40'
	$script:Minutes = 3
	$isRejected = $false

	try {
		Initialize-Window
	} catch {
		$isRejected = $true
	}

	Assert-Equal -Actual $isRejected -Expected $true -Message '-Start 与 -Minutes 同时给出应报错'

	$script:Start = ''
	Initialize-Window
	Assert-Equal -Actual $script:WindowStartText -Expected '2026-12-11 15:43:40' -Message '-Minutes 换算开始时间'
	Assert-Equal -Actual $script:WindowDirName -Expected 'window-20261211-154340-20261211-154640' -Message '时段目录名'

	$script:Minutes = 0
	$script:End = '2026-12-11 25:00:00'
	$isRejected = $false

	try {
		Initialize-Window
	} catch {
		$isRejected = $true
	}

	Assert-Equal -Actual $isRejected -Expected $true -Message '-End 格式错误应报错'
}

# 写出一个 UTF-8 无 BOM 文本文件，目录不存在时创建
function Write-FixtureFile {
	param(
		[string]$Path,
		[string]$Text
	)

	[void](New-Item -ItemType Directory -Force -Path (Split-Path $Path -Parent))
	[System.IO.File]::WriteAllText($Path, $Text, $Utf8NoBom)
}

# 用例：用临时目录中的模拟日志跑完整采集，检查包内容、脱敏、串流参数行、标识与 SHA256SUMS
function Test-FullCollection {
	Write-Host '[case] 完整采集'
	$fixtureRoot = Join-Path $CaseDir 'fixture'
	$outputDir = Join-Path $CaseDir 'out'
	$extractDir = Join-Path $CaseDir 'extract'
	$moonlightName = "Moonlight-desklink-$MoonlightStartMilliseconds.log"

	Write-FixtureFile -Path (Join-Path $fixtureRoot 'LocalAppData\DeskLink\logs\desklink.log') -Text ("time=2026-12-11T15:40:00.000+08:00 level=INFO msg=`"Build Info:`" vcs.revision=f4d70e52 out-of-window`n" + "time=2026-12-11T15:44:10.000+08:00 level=INFO msg=提示被控 session_id=ecf9abcd peer=100.84.117.73 code=65432198`n")
	Write-FixtureFile -Path (Join-Path $fixtureRoot 'ProgramData\DeskLink\logs\desk-link.log') -Text ("time=2026-12-11T15:44:00.000+08:00 level=INFO msg=`"tailnet 节点已启动`" node=win-host`n" + "time=2026-12-11T15:44:01.000+08:00 level=INFO msg=被控端端口转发已启动 tailnetAddress=100.84.117.73 pairing_id=9228abcd`n" + "time=2026-12-11T15:44:02.000+08:00 level=INFO msg=开始提交配对 PIN pin=48213579 session_id=ecf9abcd`n")
	Write-FixtureFile -Path (Join-Path $fixtureRoot 'ProgramData\DeskLink\sunshine\sunshine.log') -Text ("[2026-12-11 15:30:00.000]: Info: Sunshine version: v2026.914.233613 commit: 63d35f7`n" + "[2026-12-11 15:44:20.000]: Info: Desktop resolution [2622x1206]`n" + "[2026-12-11 15:44:20.001]: Info: Requested frame rate [60fps]`n" + "[2026-12-11 15:44:20.002]: Info: Display refresh rate [144Hz]`n" + "[2026-12-11 15:44:20.003]: Debug: salt -- SALTSECRET06`n")
	Write-FixtureFile -Path (Join-Path $fixtureRoot "AppData\DeskLink\moonlight\$moonlightName") -Text ("00:00:00 - SDL Info (0): Current Moonlight version: 6.2.0`n" + "00:00:30 - SDL Info (0): Video stream is 2622x1206x60 (format 0x1)`n" + "00:00:31 - Qt Info: Executing request: `"http://[::1]:41989/pair?uniqueid=a2bf2351bd0a2bb0&clientpairingsecret=PAIRSECRET05`"`n" + "00:10:00 - SDL Info (0): after window`n")
	Write-FixtureFile -Path (Join-Path $fixtureRoot 'ProgramData\DeskLink\connection-records.json') -Text "{`"records`":[{`"device_id`":`"dev1`",`"peer_address`":`"100.84.117.73`",`"direction`":1,`"link`":1,`"result`":1}]}`n"
	Write-FixtureFile -Path (Join-Path $fixtureRoot 'ProgramFiles\DeskLink\desklink.exe') -Text "MZ`ndep`ttailscale.com`tv1.102.4`th1:abc=`nbuild`tvcs.revision=f4d70e52dda5f843f23d69230a6aa3163ba7570a`n"

	$savedEnvironment = @{}

	foreach ($name in @('LOCALAPPDATA', 'ProgramData', 'APPDATA', 'DESKLINK_EVIDENCE_SKIP_CLOCK_PROBE')) {
		$savedEnvironment[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
	}

	try {
		[Environment]::SetEnvironmentVariable('LOCALAPPDATA', (Join-Path $fixtureRoot 'LocalAppData'), 'Process')
		[Environment]::SetEnvironmentVariable('ProgramData', (Join-Path $fixtureRoot 'ProgramData'), 'Process')
		[Environment]::SetEnvironmentVariable('APPDATA', (Join-Path $fixtureRoot 'AppData'), 'Process')
		[Environment]::SetEnvironmentVariable('DESKLINK_EVIDENCE_SKIP_CLOCK_PROBE', '1', 'Process')
		$collectorOutput = & powershell.exe -NoProfile -ExecutionPolicy Bypass -File $ScriptPath -Start '2026-12-11 15:43:40' -End '2026-12-11 15:46:40' -Output $outputDir -InstallDir (Join-Path $fixtureRoot 'ProgramFiles\DeskLink') 2>&1
		Assert-Equal -Actual $LASTEXITCODE -Expected 0 -Message "采集脚本退出码，输出 $collectorOutput"
	} finally {
		foreach ($name in $savedEnvironment.Keys) {
			[Environment]::SetEnvironmentVariable($name, $savedEnvironment[$name], 'Process')
		}
	}

	$zipFiles = @(Get-ChildItem -LiteralPath $outputDir -Filter '*.zip')
	Assert-Equal -Actual $zipFiles.Count -Expected 1 -Message 'zip 数量'

	if ($zipFiles.Count -ne 1) {
		return
	}

	Add-Type -AssemblyName System.IO.Compression.FileSystem
	[System.IO.Compression.ZipFile]::ExtractToDirectory($zipFiles[0].FullName, $extractDir)
	$packageDir = (Get-ChildItem -LiteralPath $extractDir -Directory)[0].FullName
	$windowDir = Join-Path $packageDir 'window-20261211-154340-20261211-154640'

	foreach ($relativePath in @('README.txt', 'SHA256SUMS.txt', 'metadata\collection-status.json', 'metadata\identifiers.json', 'metadata\redaction.json', 'metadata\stream-lines.txt', 'metadata\connection-records.json', 'metadata\versions-and-runtime.json', 'metadata\buildinfo\desklink.txt', 'system\os.txt', 'system\displays.txt', 'system\network-interfaces.txt', 'system\clock.txt', "window-20261211-154340-20261211-154640\moonlight\$moonlightName")) {

		if (-not (Test-Path -LiteralPath (Join-Path $packageDir $relativePath))) {
			Write-Failure "包内缺少 $relativePath"
		}
	}

	if (Test-Path -LiteralPath (Join-Path $packageDir 'raw-full')) {
		Write-Failure '包内不应有完整原始日志目录 raw-full'
	}

	foreach ($packageFile in (Get-ChildItem -LiteralPath $packageDir -Recurse -File)) {

		foreach ($secret in @('PAIRSECRET05', 'SALTSECRET06', '48213579', '65432198', '100.84.117.73')) {
			Assert-NotContains -Path $packageFile.FullName -Text $secret -Message '包内不含敏感值'
		}
	}

	Assert-NotContains -Path (Join-Path $windowDir 'desktop\desklink.log') -Text 'out-of-window' -Message '时段外记录排除'
	Assert-NotContains -Path (Join-Path $windowDir "moonlight\$moonlightName") -Text 'after window' -Message 'Moonlight 时段外记录排除'
	Assert-Contains -Path (Join-Path $packageDir 'metadata\stream-lines.txt') -Text 'window-20261211-154340-20261211-154640/sunshine/sunshine.log:1:[2026-12-11 15:44:20.000]: Info: Desktop resolution' -Message '串流参数行带文件与行号'
	Assert-Contains -Path (Join-Path $packageDir 'metadata\stream-lines.txt') -Text 'Video stream is 2622x1206x60' -Message 'Moonlight 视频格式行'
	Assert-Contains -Path (Join-Path $packageDir 'metadata\identifiers.json') -Text 'session_id=ecf9abcd' -Message '会话标识'
	Assert-Contains -Path (Join-Path $packageDir 'metadata\identifiers.json') -Text 'pairing_id=9228abcd' -Message '配对标识'
	Assert-Contains -Path (Join-Path $packageDir 'metadata\identifiers.json') -Text 'tailnetAddress=100.84.117.x' -Message '转发启动行'
	Assert-Contains -Path (Join-Path $packageDir 'metadata\connection-records.json') -Text '100.84.117.x' -Message '连接记录脱敏'
	Assert-Contains -Path (Join-Path $packageDir 'metadata\versions-and-runtime.json') -Text 'Sunshine version: v2026.914.233613' -Message 'Sunshine 版本行'
	Assert-Contains -Path (Join-Path $packageDir 'metadata\versions-and-runtime.json') -Text 'v1.102.4' -Message 'tailscale.com 版本'
	Assert-Contains -Path (Join-Path $packageDir 'metadata\collection-status.json') -Text 'DESKLINK_EVIDENCE_SKIP_CLOCK_PROBE=1' -Message '时钟探测跳过记录'

	$checksumLines = @([System.IO.File]::ReadAllLines((Join-Path $packageDir 'SHA256SUMS.txt'), $Utf8NoBom))
	$packageFileCount = @(Get-ChildItem -LiteralPath $packageDir -Recurse -File).Count
	Assert-Equal -Actual $checksumLines.Count -Expected ($packageFileCount - 1) -Message 'SHA256SUMS 覆盖除自身外全部文件'

	foreach ($checksumLine in $checksumLines) {
		$expectedHash = $checksumLine.Substring(0, 64)
		$relativePath = $checksumLine.Substring(66)
		$actualHash = Get-FileSha256 -Path (Join-Path $packageDir ($relativePath -replace '/', '\'))
		Assert-Equal -Actual $actualHash -Expected $expectedHash -Message "SHA-256 $relativePath"
	}
}

[void](New-Item -ItemType Directory -Force -Path $CaseDir)

try {
	Test-CoreRedactVectors
	Test-ProtectLogFile
	Test-LogWindow
	Test-GoBuildInfo
	Test-WindowArguments
	Test-FullCollection
} finally {
	Remove-Item -LiteralPath $CaseDir -Recurse -Force -ErrorAction SilentlyContinue
}

if ($script:FailureCount -gt 0) {
	Write-Host "[NG] 证据采集脚本测试失败 $($script:FailureCount) 项"
	exit 1
}

Write-Host '[OK] 证据采集脚本测试全部通过'
exit 0
