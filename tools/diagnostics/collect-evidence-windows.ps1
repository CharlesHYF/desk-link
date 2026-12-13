<#
在 Windows 上按时间窗口只读采集 DeskLink、Sunshine、Moonlight 的版本、日志与系统概况并输出脱敏 zip
创建日期：2026-12-11
修改日期：2026-12-12
#>

<#
.SYNOPSIS
采集 DeskLink 实机测试的日志、版本、标识、端口与系统概况，输出脱敏证据包；脚本只读，不需要管理员权限。
.EXAMPLE
powershell -NoProfile -ExecutionPolicy Bypass -File collect-evidence-windows.ps1 -Start "2026-12-11 15:43:40" -End "2026-12-11 15:46:40"
.EXAMPLE
powershell -NoProfile -ExecutionPolicy Bypass -File collect-evidence-windows.ps1 -Minutes 15
.EXAMPLE
powershell -NoProfile -ExecutionPolicy Bypass -File collect-evidence-windows.ps1 -Minutes 15 -InstallDir "D:\Apps\DeskLink"
#>
[CmdletBinding()]
param(
	[string]$Start = "",
	[string]$End = "",
	[int]$Minutes = 0,
	[string]$Output = "",
	[string]$InstallDir = ""
)

Set-StrictMode -Version 2.0

# 单项采集失败要写入 collection-status 后继续，不能中断整个采集
$ErrorActionPreference = 'Continue'

# 缺省采集时段：结束时间为当前时间，开始时间往前推这么多分钟
$DefaultWindowMinutes = 30

# 采集时段文本格式
$WindowTimeFormat = 'yyyy-MM-dd HH:mm:ss'

# 替换文字：凭据与配对参数值、tskey 与 nodekey 等密钥串沿用 packages/core/redact 的写法，PEM 块统一替换
$RedactedValue = '***'
$RedactedKey = '[已移除密钥]'
$RedactedPem = '[已移除 PEM]'

# 需要替换值的配对与串流参数名，uniqueid、uuid、phrase、devicename 不在此列
$SensitiveParamNames = 'salt|clientcert|clientchallenge|serverchallengeresp|clientpairingsecret|serverchallenge|pairingsecret|challengeresponse|plaincert|encodedcipher|rikey|rikeyid|pin'

# 安装器写入的卸载项，来源 apps/installer/internal/winsys UninstallRegistryPath 与 layout.UninstallKeyName
$UninstallRegistryKey = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\DeskLink'

# 服务名，来源 apps/installer/internal/layout ServiceCoreName 与 ServiceSunshineName
$ServiceNames = @('desk-link', 'desk-link-sunshine')

# 需要记录的进程名
$ProcessNames = @('desklink.exe', 'desk-link.exe', 'sunshine.exe', 'sunshinesvc.exe', 'Moonlight.exe')

# Sunshine 候选基准端口，来源 packages/core/ports 的 FirstCandidateBase、CandidateStep、CandidateCount 与 StandardBase
$FirstCandidateBase = 41989
$CandidateStep = 100
$CandidateCount = 20
$StandardBase = 47989

# desk-link tailnet 接口监听端口，来源服务日志 "tailnet 接口已开始监听"
$TailnetApiPort = 47980

# 读取 serverinfo 的超时秒数
$ServerInfoTimeoutSeconds = 2

# 串流参数行：Sunshine 会话的捕获、编码与码率行，Moonlight 的视频格式、码率、包大小、垂直同步与解码器行
$StreamLinePattern = 'Display refresh rate|Desktop resolution|Requested frame rate|Creating encoder|Streaming bitrate is|Minimum FPS target set to|New streaming session started|CLIENT CONNECTED|CLIENT DISCONNECTED|SCCapture stream configured|Configuring selected display|Video stream is|Video bitrate|Using custom packet size|V-sync|video decoder chosen'

# 测量时钟偏差的网络时间服务器，两端日志按本地时间对齐时需要这个偏差
$ClockReferenceServer = 'time.windows.com'

# packages/core/redact 的密钥串、邮箱、IPv4 与凭据字段正则
$SecretKeyPattern = '(?i)\btskey-[A-Za-z0-9_-]+|\b(?:nodekey|privkey|mkey|discokey|machinekey):[0-9A-Fa-f]{8,}'
$EmailPattern = '[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}'
$Ipv4Pattern = '\b(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\b'
$CredentialPattern = '(?i)(?<head>(?:code|password|pin|token|credential|secret)\b"?\s*[:=]\s*)(?<value>"(?:[^"\\]|\\.)*"|[^\s,;&}\]]+)'

# 无 BOM 的 UTF-8 编码，日志与 JSON 均按它写出
$Utf8NoBom = New-Object System.Text.UTF8Encoding($false)

$script:StatusEntries = New-Object System.Collections.ArrayList
$script:SourceEntries = New-Object System.Collections.ArrayList
$script:WindowEntries = New-Object System.Collections.ArrayList
$script:RedactionEntries = New-Object System.Collections.ArrayList
$script:BinaryEntries = New-Object System.Collections.ArrayList
$script:MarkerEntries = New-Object System.Collections.ArrayList
$script:ProcessEntries = New-Object System.Collections.ArrayList
$script:ServiceEntries = New-Object System.Collections.ArrayList
$script:HostEntries = New-Object System.Collections.ArrayList
$script:CorrelationIds = New-Object System.Collections.ArrayList
$script:ReplacementCount = 0

# 记录一项采集状态：项目、状态(collected/missing/unreadable/failed/skipped)、路径、说明
function Add-CollectionStatus {
	param(
		[string]$Item,
		[string]$Status,
		[string]$Path = '',
		[string]$Detail = ''
	)

	[void]$script:StatusEntries.Add([ordered]@{
		item = $Item
		status = $Status
		path = $(if ($Path -eq '') { $null } else { $Path })
		detail = $(if ($Detail -eq '') { $null } else { $Detail })
	})
}

# 判断当前进程是否以管理员身份运行
function Test-IsElevated {
	$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
	$principal = New-Object Security.Principal.WindowsPrincipal($identity)

	return $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

# 读不到文件时给出的原因，未提权时提示以管理员身份重新运行
function Get-UnreadableReason {
	param([string]$ErrorText)

	if (Test-IsElevated) {
		return "以管理员身份运行仍无法读取：$ErrorText"
	}

	return "当前未以管理员身份运行，可在管理员 PowerShell 中重新执行：$ErrorText"
}

# 计算文件 SHA-256，读取失败时返回 null
function Get-FileSha256 {
	param([string]$Path)

	try {
		return (Get-FileHash -Algorithm SHA256 -LiteralPath $Path -ErrorAction Stop).Hash.ToLowerInvariant()
	} catch {
		return $null
	}
}

# 以共享读写方式读取文本，正在写日志的进程不会阻止读取
function Read-SharedText {
	param([string]$Path)

	$stream = New-Object System.IO.FileStream($Path, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, ([System.IO.FileShare]::ReadWrite -bor [System.IO.FileShare]::Delete))

	try {
		$reader = New-Object System.IO.StreamReader($stream, $Utf8NoBom, $true)

		try {
			return $reader.ReadToEnd()
		} finally {
			$reader.Dispose()
		}
	} finally {
		$stream.Dispose()
	}
}

# 把文本切成行，每行保留原有的行尾
function Split-TextLines {
	param([string]$Text)

	$lines = New-Object System.Collections.ArrayList
	$matches = [regex]::Matches($Text, '[^\n]*\n|[^\n]+$')

	foreach ($lineMatch in $matches) {
		[void]$lines.Add($lineMatch.Value)
	}

	return ,$lines
}

# 替换一行中某种形式的敏感参数值，已是占位文字或为空的值不计数
function Hide-SensitivePattern {
	param(
		[string]$Line,
		[string]$Pattern
	)

	$evaluator = [System.Text.RegularExpressions.MatchEvaluator]{
		param($match)

		$value = $match.Groups['value'].Value

		if ($value -eq '' -or $value -eq $RedactedValue) {
			return $match.Value
		}

		$script:ReplacementCount++

		return $match.Groups['head'].Value + $RedactedValue
	}

	return [regex]::Replace($Line, $Pattern, $evaluator)
}

# 替换一行中完整出现在同一行的 PEM 块，遇到没有结束标记的块时进入跨行状态
function Hide-InlinePem {
	param([string]$Line)

	$result = ''
	$rest = $Line

	while ($true) {
		$beginIndex = $rest.IndexOf('-----BEGIN ')

		if ($beginIndex -lt 0) {
			break
		}

		$result += $rest.Substring(0, $beginIndex) + $RedactedPem
		$afterBegin = $rest.Substring($beginIndex)
		$endIndex = $afterBegin.IndexOf('-----END ')
		$script:ReplacementCount++

		if ($endIndex -lt 0) {
			$script:IsInPem = $true

			return $result
		}

		$afterEnd = $afterBegin.Substring($endIndex + 9)
		$closeIndex = $afterEnd.IndexOf('-----')

		if ($closeIndex -lt 0) {
			$rest = ''
		} else {
			$rest = $afterEnd.Substring($closeIndex + 5)
		}
	}

	return $result + $rest
}

# 判断 IPv4 文本合法：四段、每段不超过 255 且没有前导零
function Test-ValidIpv4 {
	param([string]$Address)

	$octets = $Address.Split('.')

	if ($octets.Count -ne 4) {
		return $false
	}

	foreach ($octet in $octets) {

		if ($octet.Length -lt 1 -or $octet.Length -gt 3 -or [int]$octet -gt 255) {
			return $false
		}

		if ($octet.Length -gt 1 -and $octet.StartsWith('0')) {
			return $false
		}
	}

	return $true
}

# 判断 IPv6 文本合法：最多一个 ::，每组 1 到 4 位十六进制，没有 :: 时必须 8 组
function Test-ValidIpv6 {
	param([string]$Address)

	$doubleIndex = $Address.IndexOf('::')

	if ($doubleIndex -ge 0 -and $Address.IndexOf('::', $doubleIndex + 2) -ge 0) {
		return $false
	}

	if ($doubleIndex -lt 0 -and ($Address.StartsWith(':') -or $Address.EndsWith(':'))) {
		return $false
	}

	$groups = $Address.Split(':')
	$emptyCount = 0

	foreach ($group in $groups) {

		if ($group -eq '') {
			$emptyCount++

			continue
		}

		if ($group.Length -gt 4 -or $group -notmatch '^[0-9A-Fa-f]+$') {
			return $false
		}
	}

	if ($doubleIndex -lt 0) {
		return ($groups.Count -eq 8)
	}

	return (($groups.Count - $emptyCount) -le 7)
}

# 判断 IPv6 是未指定地址 :: 或回环地址 ::1，这两类保持原样
function Test-SpecialIpv6 {
	param([string]$Address)

	$groups = $Address.Split(':')
	$nonzeroCount = 0
	$lastNonzero = -1

	for ($groupIndex = 0; $groupIndex -lt $groups.Count; $groupIndex++) {

		if ($groups[$groupIndex] -ne '' -and $groups[$groupIndex] -notmatch '^0+$') {
			$nonzeroCount++
			$lastNonzero = $groupIndex
		}
	}

	if ($nonzeroCount -eq 0) {
		return $true
	}

	return ($nonzeroCount -eq 1 -and $lastNonzero -eq ($groups.Count - 1) -and $groups[$groups.Count - 1] -match '^0*1$')
}

# 脱敏一个由十六进制数字与冒号组成的片段，含两个以上冒号且是非回环 IPv6 时把末组替换为 x
function Protect-Ipv6Candidate {
	param([string]$Candidate)

	if (($Candidate.Length - $Candidate.Replace(':', '').Length) -lt 2) {
		return $Candidate
	}

	$prefix = ''
	$suffix = ''
	$core = $Candidate

	if ($core.StartsWith(':') -and -not $core.StartsWith('::')) {
		$prefix = ':'
		$core = $core.Substring(1)
	}

	if ($core.EndsWith(':') -and -not $core.EndsWith('::')) {
		$suffix = ':'
		$core = $core.Substring(0, $core.Length - 1)
	}

	if (-not (Test-ValidIpv6 -Address $core) -or (Test-SpecialIpv6 -Address $core)) {
		return $Candidate
	}

	$script:ReplacementCount++

	return $prefix + $core.Substring(0, $core.LastIndexOf(':') + 1) + 'x' + $suffix
}

# 按 packages/core/redact 规则脱敏一行：密钥串、邮箱、非回环 IPv4 与 IPv6 末段、凭据字段值
function Protect-CoreText {
	param([string]$Line)

	$keyEvaluator = [System.Text.RegularExpressions.MatchEvaluator]{
		param($match)

		$script:ReplacementCount++

		return $RedactedKey
	}
	$emailEvaluator = [System.Text.RegularExpressions.MatchEvaluator]{
		param($match)

		$script:ReplacementCount++

		return $match.Value.Substring(0, 1) + '***' + $match.Value.Substring($match.Value.IndexOf('@'))
	}
	$ipv4Evaluator = [System.Text.RegularExpressions.MatchEvaluator]{
		param($match)

		if (-not (Test-ValidIpv4 -Address $match.Value) -or $match.Value.StartsWith('127.')) {
			return $match.Value
		}

		$script:ReplacementCount++

		return $match.Value.Substring(0, $match.Value.LastIndexOf('.') + 1) + 'x'
	}
	$ipv6Evaluator = [System.Text.RegularExpressions.MatchEvaluator]{
		param($match)

		return Protect-Ipv6Candidate -Candidate $match.Value
	}
	$credentialEvaluator = [System.Text.RegularExpressions.MatchEvaluator]{
		param($match)

		$value = $match.Groups['value'].Value

		if ($value -eq $RedactedValue -or $value -eq ('"' + $RedactedValue + '"')) {
			return $match.Value
		}

		$script:ReplacementCount++

		if ($value.StartsWith('"')) {
			return $match.Groups['head'].Value + '"' + $RedactedValue + '"'
		}

		return $match.Groups['head'].Value + $RedactedValue
	}

	$Line = [regex]::Replace($Line, $SecretKeyPattern, $keyEvaluator)

	if ($Line.Contains('@')) {
		$Line = [regex]::Replace($Line, $EmailPattern, $emailEvaluator)
	}

	$Line = [regex]::Replace($Line, $Ipv4Pattern, $ipv4Evaluator)

	if ($Line.Contains(':')) {
		$Line = [regex]::Replace($Line, '[0-9A-Fa-f:]+x?', $ipv6Evaluator)
	}

	return [regex]::Replace($Line, $CredentialPattern, $credentialEvaluator)
}

# 逐行脱敏日志，规则对齐 packages/core/redact 并另外替换配对参数与 PEM 块，写出脱敏文件并返回替换次数与行数
function Protect-LogFile {
	param(
		[string]$SourcePath,
		[string]$OutputPath
	)

	$queryPattern = '(?<![A-Za-z0-9_])(?<head>(?:' + $SensitiveParamNames + ')=)(?<value>[^&"'' \t<>\r]*)'
	$debugPattern = '(?<![A-Za-z0-9_])(?<head>(?:' + $SensitiveParamNames + ') -- )(?<value>[^ \t\r]*)'
	$xmlPattern = '(?<head><(?:' + $SensitiveParamNames + ')>)(?<value>[^<\r]*)'
	$flagPattern = '(?<![A-Za-z0-9_])(?<head>--pin )(?<value>[^ \t"''\r]*)'
	$script:ReplacementCount = 0
	$script:IsInPem = $false
	$builder = New-Object System.Text.StringBuilder
	$lines = Split-TextLines -Text (Read-SharedText -Path $SourcePath)

	foreach ($rawLine in $lines) {
		$lineEnd = ''
		$content = $rawLine

		if ($content.EndsWith("`r`n")) {
			$lineEnd = "`r`n"
			$content = $content.Substring(0, $content.Length - 2)
		} elseif ($content.EndsWith("`n")) {
			$lineEnd = "`n"
			$content = $content.Substring(0, $content.Length - 1)
		}

		if ($script:IsInPem) {
			$endIndex = $content.IndexOf('-----END ')

			if ($endIndex -lt 0) {
				$content = $RedactedPem
			} else {
				$afterEnd = $content.Substring($endIndex + 9)
				$closeIndex = $afterEnd.IndexOf('-----')
				$script:IsInPem = $false

				if ($closeIndex -lt 0) {
					$content = $RedactedPem
				} else {
					$content = $RedactedPem + (Hide-InlinePem -Line $afterEnd.Substring($closeIndex + 5))
				}
			}
		} else {
			$content = Hide-InlinePem -Line $content
		}

		$content = Protect-CoreText -Line $content
		$content = Hide-SensitivePattern -Line $content -Pattern $queryPattern
		$content = Hide-SensitivePattern -Line $content -Pattern $debugPattern
		$content = Hide-SensitivePattern -Line $content -Pattern $xmlPattern
		$content = Hide-SensitivePattern -Line $content -Pattern $flagPattern
		[void]$builder.Append($content).Append($lineEnd)
	}

	[System.IO.File]::WriteAllText($OutputPath, $builder.ToString(), $Utf8NoBom)

	return [ordered]@{
		replacements = $script:ReplacementCount
		lines = $lines.Count
	}
}

# 截取时段内的日志记录，没有时间戳的续行归入前一条，Moonlight 行首相对时间按起点换算
function Get-LogWindow {
	param(
		[string]$SourcePath,
		[string]$OutputPath,
		$MoonlightBase
	)

	$builder = New-Object System.Text.StringBuilder
	$isInWindow = $false
	$records = 0
	$lineCount = 0
	$firstRecord = $null
	$lastRecord = $null
	$lines = Split-TextLines -Text ([System.IO.File]::ReadAllText($SourcePath, $Utf8NoBom))

	foreach ($rawLine in $lines) {
		$stamp = $null
		$slogMatch = [regex]::Match($rawLine, '^time=(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2}:\d{2})')
		$sunshineMatch = [regex]::Match($rawLine, '^\[(\d{4}-\d{2}-\d{2}) (\d{2}:\d{2}:\d{2})')
		$moonlightMatch = [regex]::Match($rawLine, '^(\d{2}):(\d{2}):(\d{2}) - ')

		if ($slogMatch.Success) {
			$stamp = $slogMatch.Groups[1].Value + ' ' + $slogMatch.Groups[2].Value
		} elseif ($sunshineMatch.Success) {
			$stamp = $sunshineMatch.Groups[1].Value + ' ' + $sunshineMatch.Groups[2].Value
		} elseif ($null -ne $MoonlightBase -and $moonlightMatch.Success) {
			$offsetSeconds = [int]$moonlightMatch.Groups[1].Value * 3600 + [int]$moonlightMatch.Groups[2].Value * 60 + [int]$moonlightMatch.Groups[3].Value
			$stamp = $MoonlightBase.AddSeconds($offsetSeconds).ToString($WindowTimeFormat)
		}

		if ($null -ne $stamp) {
			$isInWindow = ([string]::CompareOrdinal($stamp, $script:WindowStartText) -ge 0) -and ([string]::CompareOrdinal($stamp, $script:WindowEndText) -le 0)

			if ($isInWindow) {
				$records++

				if ($null -eq $firstRecord) {
					$firstRecord = $stamp
				}

				$lastRecord = $stamp
			}
		}

		if ($isInWindow) {
			[void]$builder.Append($rawLine)
			$lineCount++
		}
	}

	[System.IO.File]::WriteAllText($OutputPath, $builder.ToString(), $Utf8NoBom)

	return [ordered]@{
		records = $records
		lines = $lineCount
		first_record = $firstRecord
		last_record = $lastRecord
	}
}

# 从 Moonlight 日志文件名解析进程起点本地时间，13 位为毫秒、10 位为秒，解析失败返回 null
function Get-MoonlightBaseTime {
	param([string]$FileName)

	$nameMatch = [regex]::Match($FileName, '^Moonlight-(?:desklink-)?(\d+)\.log$')

	if (-not $nameMatch.Success) {
		return $null
	}

	$digits = $nameMatch.Groups[1].Value

	if ($digits.Length -eq 13) {
		return [DateTimeOffset]::FromUnixTimeMilliseconds([long]$digits).LocalDateTime
	}

	if ($digits.Length -eq 10) {
		return [DateTimeOffset]::FromUnixTimeSeconds([long]$digits).LocalDateTime
	}

	return $null
}

# 采集单个日志文件：脱敏到工作目录、截取时段放入包内、记录来源、替换次数与时段摘要
function Save-LogFile {
	param(
		[string]$Category,
		[System.IO.FileInfo]$File
	)

	$windowRelative = "$($script:WindowDirName)/$Category/$($File.Name)"
	$fullPath = Join-Path $script:RedactedDir (Join-Path $Category $File.Name)
	$windowPath = Join-Path $script:PackageDir ($windowRelative -replace '/', '\')
	$moonlightBase = $null

	[void](New-Item -ItemType Directory -Force -Path (Split-Path $fullPath -Parent))
	[void](New-Item -ItemType Directory -Force -Path (Split-Path $windowPath -Parent))

	if ($Category -eq 'moonlight') {
		$moonlightBase = Get-MoonlightBaseTime -FileName $File.Name
	}

	try {
		$redaction = Protect-LogFile -SourcePath $File.FullName -OutputPath $fullPath
	} catch {
		Add-CollectionStatus -Item "logs:${Category}:$($File.Name)" -Status 'unreadable' -Path $File.FullName -Detail (Get-UnreadableReason -ErrorText $_.Exception.Message)

		return
	}

	$summary = Get-LogWindow -SourcePath $fullPath -OutputPath $windowPath -MoonlightBase $moonlightBase
	$redactedLines = (Split-TextLines -Text ([System.IO.File]::ReadAllText($fullPath, $Utf8NoBom))).Count

	[void]$script:SourceEntries.Add([ordered]@{
		category = $Category
		name = $File.Name
		source = $File.FullName
		size = $File.Length
		modified_at = $File.LastWriteTime.ToString('yyyy-MM-ddTHH:mm:sszzz')
		sha256 = Get-FileSha256 -Path $File.FullName
		package_window = $windowRelative
	})
	[void]$script:WindowEntries.Add([ordered]@{
		category = $Category
		name = $File.Name
		records = $summary.records
		lines = $summary.lines
		first_record = $summary.first_record
		last_record = $summary.last_record
		moonlight_base_time = $(if ($null -eq $moonlightBase) { $null } else { $moonlightBase.ToString($WindowTimeFormat) })
	})
	[void]$script:RedactionEntries.Add([ordered]@{
		category = $Category
		name = $File.Name
		replacements = $redaction.replacements
		source_lines = $redaction.lines
		redacted_lines = $redactedLines
		is_line_count_equal = ($redaction.lines -eq $redactedLines)
	})
	Add-CollectionStatus -Item "logs:${Category}:$($File.Name)" -Status 'collected' -Path $File.FullName
}

# 采集一个目录下的一类日志，参数为分类名、目录与文件名正则；读不到的目录或文件写入采集状态后跳过
function Save-LogGroup {
	param(
		[string]$Category,
		[string]$Directory,
		[string]$NamePattern
	)

	if ($Directory -eq '' -or -not (Test-Path -LiteralPath $Directory)) {
		Add-CollectionStatus -Item "logs:$Category" -Status 'missing' -Path $Directory -Detail '目录不存在'

		return
	}

	try {
		$files = Get-ChildItem -LiteralPath $Directory -File -ErrorAction Stop
	} catch {
		Add-CollectionStatus -Item "logs:$Category" -Status 'unreadable' -Path $Directory -Detail (Get-UnreadableReason -ErrorText $_.Exception.Message)

		return
	}

	$matchedCount = 0

	foreach ($file in $files) {

		if ($file.Name -notmatch $NamePattern) {
			continue
		}

		$matchedCount++
		Save-LogFile -Category $Category -File $file
	}

	if ($matchedCount -eq 0) {
		Add-CollectionStatus -Item "logs:$Category" -Status 'missing' -Path $Directory -Detail "目录内没有匹配 $NamePattern 的日志"
	}
}

# 获取安装目录：优先 -InstallDir 参数，其次卸载项 InstallLocation，最后 ProgramFiles\DeskLink
function Get-InstallDir {

	if ($InstallDir -ne '') {
		return $InstallDir.TrimEnd('\')
	}

	$entry = Get-ItemProperty -Path $UninstallRegistryKey -ErrorAction SilentlyContinue

	if ($null -ne $entry -and $null -ne $entry.PSObject.Properties['InstallLocation'] -and $entry.InstallLocation -ne '') {
		return $entry.InstallLocation.TrimEnd('\')
	}

	return Join-Path $env:ProgramFiles 'DeskLink'
}

# 读取 sunshine.conf 中的一个键，读不到返回 null
function Get-SunshineConfigValue {
	param([string]$Key)

	if ($null -eq $script:SunshineConfigText) {
		return $null
	}

	$valueMatch = [regex]::Match($script:SunshineConfigText, '(?m)^\s*' + [regex]::Escape($Key) + '\s*=\s*(.+?)\s*$')

	if ($valueMatch.Success) {
		return $valueMatch.Groups[1].Value
	}

	return $null
}

# 读取 sunshine.conf：服务模式在 <安装目录>\sunshine\config，旧位置在数据目录 sunshine 下
function Read-SunshineConfig {
	$candidates = @(
		(Join-Path $script:InstallDir 'sunshine\config\sunshine.conf'),
		(Join-Path $script:DataDir 'sunshine\sunshine.conf')
	)

	foreach ($candidate in $candidates) {

		if (-not (Test-Path -LiteralPath $candidate)) {
			continue
		}

		try {
			$script:SunshineConfigText = Read-SharedText -Path $candidate
			$script:SunshineConfigPath = $candidate
			Add-CollectionStatus -Item 'sunshine-config' -Status 'collected' -Path $candidate -Detail '只读取 port 与 log_path'

			return
		} catch {
			Add-CollectionStatus -Item 'sunshine-config' -Status 'unreadable' -Path $candidate -Detail (Get-UnreadableReason -ErrorText $_.Exception.Message)
		}
	}

	if ($null -eq $script:SunshineConfigPath) {
		Add-CollectionStatus -Item 'sunshine-config' -Status 'missing' -Path $candidates[0] -Detail '没有可读的 sunshine.conf'
	}
}

# 采集全部日志：桌面端、后台服务、Sunshine 与 Moonlight
function Save-AllLogs {
	# 桌面端日志目录来源 packages/core/logging DesktopLogDir
	Save-LogGroup -Category 'desktop' -Directory (Join-Path $env:LOCALAPPDATA 'DeskLink\logs') -NamePattern '^desklink\.log(\.\d+)?$'

	# 服务日志目录来源 apps/installer/internal/layout LogsDir
	Save-LogGroup -Category 'service' -Directory (Join-Path $script:DataDir 'logs') -NamePattern '^desk-link\.log(\.\d+)?$'

	# Sunshine 日志位置取 sunshine.conf 的 log_path，读不到时用数据目录 sunshine 下的默认位置
	$sunshineLogPath = Get-SunshineConfigValue -Key 'log_path'
	$sunshineLogDir = Join-Path $script:DataDir 'sunshine'

	if ($null -ne $sunshineLogPath) {
		$sunshineLogDir = Split-Path $sunshineLogPath -Parent
	}

	Save-LogGroup -Category 'sunshine' -Directory $sunshineLogDir -NamePattern '^sunshine\.log(\.\d+)?$'

	# Moonlight 配置目录来源 apps/desktop/internal/moonlight GetConfigDir，Windows 的 UserConfigDir 是 %APPDATA%
	Save-LogGroup -Category 'moonlight' -Directory $script:MoonlightConfigDir -NamePattern '^Moonlight-[A-Za-z0-9-]+\.log$'
}

# 从 Go 程序读取内嵌构建信息：DeskLink 版本、提交号、是否有未提交改动与 tailscale.com(tsnet) 版本，不需要安装 go
function Read-GoBuildInfo {
	param([string]$Path)

	$lines = New-Object System.Collections.ArrayList

	try {
		$text = [System.Text.Encoding]::GetEncoding(28591).GetString([System.IO.File]::ReadAllBytes($Path))
	} catch {
		return ,$lines
	}

	$pattern = "core/version\.Version=[A-Za-z0-9._+-]+|build`tvcs\.(?:revision|time|modified)=[^`t\n]+|dep`ttailscale\.com`tv[^`t\n]+"

	foreach ($match in [regex]::Matches($text, $pattern)) {

		if (-not $lines.Contains($match.Value)) {
			[void]$lines.Add($match.Value)
		}
	}

	$lines.Sort([System.StringComparer]::Ordinal)

	return ,$lines
}

# 在构建信息行中获取指定前缀之后的值，没有时返回 null
function Get-BuildInfoValue {
	param(
		$Lines,
		[string]$Prefix
	)

	foreach ($line in $Lines) {
		$prefixIndex = $line.IndexOf($Prefix)

		if ($prefixIndex -ge 0) {
			return $line.Substring($prefixIndex + $Prefix.Length)
		}
	}

	return $null
}

# 记录一个程序文件的路径、SHA-256、文件版本与程序自报版本，Go 程序另外保存内嵌构建信息
function Add-BinaryRecord {
	param(
		[string]$Role,
		[string]$Path,
		[string]$ReportedVersion = '',
		[switch]$IsGoBinary
	)

	if (-not (Test-Path -LiteralPath $Path)) {
		Add-CollectionStatus -Item "binary:$Role" -Status 'missing' -Path $Path -Detail '程序不存在'

		return
	}

	$versionInfo = $null

	try {
		$versionInfo = [System.Diagnostics.FileVersionInfo]::GetVersionInfo($Path)
	} catch {
		$versionInfo = $null
	}

	$buildInfo = New-Object System.Collections.ArrayList
	$buildInfoRelative = $null

	if ($IsGoBinary) {
		$buildInfo = Read-GoBuildInfo -Path $Path
	}

	if ($buildInfo.Count -gt 0) {
		$buildInfoRelative = "metadata/buildinfo/$Role.txt"
		[void](New-Item -ItemType Directory -Force -Path (Join-Path $script:PackageDir 'metadata\buildinfo'))
		[System.IO.File]::WriteAllText((Join-Path $script:PackageDir ($buildInfoRelative -replace '/', '\')), (($buildInfo -join "`n") + "`n"), $Utf8NoBom)
	}

	[void]$script:BinaryEntries.Add([ordered]@{
		role = $Role
		path = $Path
		sha256 = Get-FileSha256 -Path $Path
		file_version = $(if ($null -eq $versionInfo) { $null } else { $versionInfo.FileVersion })
		product_version = $(if ($null -eq $versionInfo) { $null } else { $versionInfo.ProductVersion })
		reported_version = $(if ($ReportedVersion -eq '') { $null } else { $ReportedVersion })
		build_version = Get-BuildInfoValue -Lines $buildInfo -Prefix 'core/version.Version='
		vcs_revision = Get-BuildInfoValue -Lines $buildInfo -Prefix "build`tvcs.revision="
		vcs_modified = Get-BuildInfoValue -Lines $buildInfo -Prefix "build`tvcs.modified="
		tailscale_version = Get-BuildInfoValue -Lines $buildInfo -Prefix "dep`ttailscale.com`t"
		go_buildinfo = $buildInfoRelative
	})
	Add-CollectionStatus -Item "binary:$Role" -Status 'collected' -Path $Path
}

# 原样收录 Sunshine 交付标记 desklink-sunshine.json，查找 Sunshine 目录与安装目录
function Save-DeliveryMarker {
	$candidates = @(
		(Join-Path $script:InstallDir 'sunshine\desklink-sunshine.json'),
		(Join-Path $script:InstallDir 'desklink-sunshine.json')
	)

	foreach ($candidate in $candidates) {

		if (-not (Test-Path -LiteralPath $candidate)) {
			continue
		}

		$markerDir = Join-Path $script:PackageDir 'metadata\sunshine-delivery'
		[void](New-Item -ItemType Directory -Force -Path $markerDir)

		try {
			Copy-Item -LiteralPath $candidate -Destination (Join-Path $markerDir 'desklink-sunshine.json') -ErrorAction Stop
			[void]$script:MarkerEntries.Add([ordered]@{
				source = $candidate
				sha256 = Get-FileSha256 -Path $candidate
				package_path = 'metadata/sunshine-delivery/desklink-sunshine.json'
			})
			Add-CollectionStatus -Item 'sunshine-delivery-marker' -Status 'collected' -Path $candidate
		} catch {
			Add-CollectionStatus -Item 'sunshine-delivery-marker' -Status 'unreadable' -Path $candidate -Detail (Get-UnreadableReason -ErrorText $_.Exception.Message)
		}

		return
	}

	Add-CollectionStatus -Item 'sunshine-delivery-marker' -Status 'missing' -Path $candidates[0] -Detail '没有 desklink-sunshine.json，旧版本 Sunshine 不带该标记'
}

# 从日志中获取最后一次出现的匹配行，按文件修改时间从旧到新查找，参数为匹配文字与目录
function Find-LastLogLine {
	param(
		[string]$Pattern,
		[string]$Directory
	)

	$foundLine = $null

	if (-not (Test-Path -LiteralPath $Directory)) {
		return $null
	}

	foreach ($file in (Get-ChildItem -LiteralPath $Directory -File | Sort-Object LastWriteTime)) {

		foreach ($line in [System.IO.File]::ReadAllLines($file.FullName, $Utf8NoBom)) {

			if ($line.Contains($Pattern)) {
				$foundLine = $line
			}
		}
	}

	return $foundLine
}

# 采集版本、进程与服务状态
function Save-VersionsAndRuntime {
	$coreServiceExe = Join-Path $script:InstallDir 'desk-link.exe'
	$reportedVersion = ''

	# desk-link version 子命令只打印 packages/core/version 的版本号，来源 apps/host-service/cmd/desk-link/main.go
	if (Test-Path -LiteralPath $coreServiceExe) {

		try {
			$reportedVersion = ((& $coreServiceExe 'version' 2>$null) | Select-Object -First 1)

			if ($null -eq $reportedVersion) {
				$reportedVersion = ''
			}
		} catch {
			$reportedVersion = ''
		}
	}

	# 程序位置来源 apps/installer/internal/layout：DesktopExe、CoreServiceExe、SunshineExe、SunshineServiceExe、MoonlightExe
	Add-BinaryRecord -Role 'desklink' -Path (Join-Path $script:InstallDir 'desklink.exe') -IsGoBinary
	Add-BinaryRecord -Role 'desk-link' -Path $coreServiceExe -ReportedVersion $reportedVersion -IsGoBinary
	Add-BinaryRecord -Role 'sunshine' -Path (Join-Path $script:InstallDir 'sunshine\sunshine.exe')
	Add-BinaryRecord -Role 'sunshinesvc' -Path (Join-Path $script:InstallDir 'sunshine\tools\sunshinesvc.exe')
	Add-BinaryRecord -Role 'moonlight' -Path (Join-Path $script:InstallDir 'moonlight\Moonlight.exe')
	Save-DeliveryMarker

	$script:SunshineLogVersion = Find-LastLogLine -Pattern 'Sunshine version:' -Directory (Join-Path $script:RedactedDir 'sunshine')
	$script:MoonlightLogVersion = Find-LastLogLine -Pattern 'Current Moonlight version:' -Directory (Join-Path $script:RedactedDir 'moonlight')
	$script:DesktopBuildLine = Find-LastLogLine -Pattern 'Build Info:' -Directory (Join-Path $script:RedactedDir 'desktop')
	$script:TailnetNodeLine = Find-LastLogLine -Pattern 'tailnet 节点已启动' -Directory (Join-Path $script:RedactedDir 'service')
	$script:TailnetForwardLine = Find-LastLogLine -Pattern '被控端端口转发已启动' -Directory (Join-Path $script:RedactedDir 'service')

	try {
		$processes = Get-CimInstance -ClassName Win32_Process -ErrorAction Stop

		foreach ($process in $processes) {

			if ($ProcessNames -notcontains $process.Name) {
				continue
			}

			[void]$script:ProcessEntries.Add([ordered]@{
				name = $process.Name
				pid = $process.ProcessId
				ppid = $process.ParentProcessId
				started_at = $(if ($null -eq $process.CreationDate) { $null } else { $process.CreationDate.ToString('yyyy-MM-ddTHH:mm:ss.fffzzz') })
				executable_path = $process.ExecutablePath
			})
			[void]$script:ProcessIds.Add([int]$process.ProcessId)
		}

		Add-CollectionStatus -Item 'processes' -Status 'collected' -Detail '未提权时 SYSTEM 进程的 executable_path 为空'
	} catch {
		Add-CollectionStatus -Item 'processes' -Status 'failed' -Detail $_.Exception.Message
	}

	foreach ($serviceName in $ServiceNames) {
		$service = Get-CimInstance -ClassName Win32_Service -Filter "Name='$serviceName'" -ErrorAction SilentlyContinue

		if ($null -eq $service) {
			Add-CollectionStatus -Item "service:$serviceName" -Status 'missing' -Detail '服务不存在'

			continue
		}

		[void]$script:ServiceEntries.Add([ordered]@{
			name = $service.Name
			state = $service.State
			start_mode = $service.StartMode
			pid = $service.ProcessId
			path_name = $service.PathName
		})
		Add-CollectionStatus -Item "service:$serviceName" -Status 'collected'
	}
}

# 读取 serverinfo 中的 uniqueid 与 appversion，失败返回 null
function Get-ServerInfo {
	param([int]$Port)

	try {
		$response = Invoke-WebRequest -UseBasicParsing -TimeoutSec $ServerInfoTimeoutSeconds -Uri "http://127.0.0.1:$Port/serverinfo" -ErrorAction Stop
		$uniqueMatch = [regex]::Match($response.Content, '<uniqueid>([^<]*)</uniqueid>')
		$versionMatch = [regex]::Match($response.Content, '<appversion>([^<]*)</appversion>')

		if (-not $uniqueMatch.Success) {
			return $null
		}

		return [ordered]@{
			uniqueid = $uniqueMatch.Groups[1].Value
			appversion = $(if ($versionMatch.Success) { $versionMatch.Groups[1].Value } else { $null })
		}
	} catch {
		return $null
	}
}

# 采集标识：Moonlight 客户端 uniqueid、Moonlight 保存的对端主机、本机 Sunshine 主机 UUID
function Save-Identifiers {
	$settingsPath = $null

	foreach ($candidate in @((Join-Path $script:MoonlightConfigDir 'Moonlight Game Streaming Project\Moonlight.ini'), (Join-Path $script:MoonlightConfigDir 'moonlight-stream.com\Moonlight.ini'))) {

		if (Test-Path -LiteralPath $candidate) {
			$settingsPath = $candidate

			break
		}
	}

	if ($null -eq $settingsPath) {
		Add-CollectionStatus -Item 'moonlight-settings' -Status 'missing' -Path $script:MoonlightConfigDir -Detail '没有 Moonlight.ini'
	} else {

		try {
			$section = ''
			$hostNames = @{}
			$hostUuids = New-Object System.Collections.ArrayList

			# 只读出 [General] uniqueid 与 [hosts] 的 uuid、hostname，不复制 Moonlight.ini
			foreach ($line in (Split-TextLines -Text (Read-SharedText -Path $settingsPath))) {
				$trimmed = $line.TrimEnd("`r", "`n")

				if ($trimmed.StartsWith('[')) {
					$section = $trimmed

					continue
				}

				if ($section -eq '[General]' -and $trimmed.StartsWith('uniqueid=')) {
					$script:MoonlightClientUniqueId = $trimmed.Substring(9)
				}

				$hostMatch = [regex]::Match($trimmed, '^(\d+)\\(uuid|hostname)=(.*)$')

				if ($section -eq '[hosts]' -and $hostMatch.Success) {

					if ($hostMatch.Groups[2].Value -eq 'uuid') {
						[void]$hostUuids.Add(@($hostMatch.Groups[1].Value, $hostMatch.Groups[3].Value))
					} else {
						$hostNames[$hostMatch.Groups[1].Value] = $hostMatch.Groups[3].Value
					}
				}
			}

			foreach ($hostUuid in $hostUuids) {
				[void]$script:HostEntries.Add([ordered]@{
					index = [int]$hostUuid[0]
					uuid = $hostUuid[1]
					hostname = $hostNames[$hostUuid[0]]
				})
			}

			$script:MoonlightSettingsPath = $settingsPath
			Add-CollectionStatus -Item 'moonlight-settings' -Status 'collected' -Path $settingsPath -Detail '只读取 [General] uniqueid 与 [hosts] 的 uuid、hostname'
		} catch {
			Add-CollectionStatus -Item 'moonlight-settings' -Status 'unreadable' -Path $settingsPath -Detail (Get-UnreadableReason -ErrorText $_.Exception.Message)
		}
	}

	$configuredPort = Get-SunshineConfigValue -Key 'port'

	if ($null -ne $configuredPort -and $configuredPort -match '^\d+$') {
		$script:SunshinePort = [int]$configuredPort
		$script:SunshinePortSource = "$($script:SunshineConfigPath) port"
	} else {

		for ($candidateIndex = 0; $candidateIndex -lt $CandidateCount; $candidateIndex++) {
			$candidatePort = $FirstCandidateBase + $candidateIndex * $CandidateStep

			if ($null -ne (Get-ServerInfo -Port $candidatePort)) {
				$script:SunshinePort = $candidatePort
				$script:SunshinePortSource = '探测候选端口(packages/core/ports 候选基准)'

				break
			}
		}
	}

	if ($null -eq $script:SunshinePort) {
		Add-CollectionStatus -Item 'sunshine-serverinfo' -Status 'missing' -Detail '取不到 Sunshine 端口或 Sunshine 没有运行'

		return
	}

	$serverInfo = Get-ServerInfo -Port $script:SunshinePort
	$serverInfoUrl = "http://127.0.0.1:$($script:SunshinePort)/serverinfo"

	if ($null -eq $serverInfo) {
		Add-CollectionStatus -Item 'sunshine-serverinfo' -Status 'failed' -Path $serverInfoUrl -Detail '响应中没有 uniqueid，Sunshine 可能没有运行'

		return
	}

	$script:SunshineHostUuid = $serverInfo.uniqueid
	$script:SunshineProtocolVersion = $serverInfo.appversion
	Add-CollectionStatus -Item 'sunshine-serverinfo' -Status 'collected' -Path $serverInfoUrl -Detail '只记录 uniqueid 与 appversion'
}

# 按日志规则脱敏多行文本后写入文件
function Write-RedactedText {
	param(
		[string]$Path,
		$Lines
	)

	$redactedLines = New-Object System.Collections.ArrayList

	foreach ($line in $Lines) {
		[void]$redactedLines.Add((Protect-CoreText -Line ([string]$line)))
	}

	[System.IO.File]::WriteAllText($Path, (($redactedLines -join "`r`n") + "`r`n"), $Utf8NoBom)
}

# 截取时段日志中的串流参数行写入 metadata/stream-lines.txt，每行前缀为包内文件与行号
function Save-StreamLines {
	$streamLines = New-Object System.Collections.ArrayList
	$windowRoot = Join-Path $script:PackageDir $script:WindowDirName
	$prefixLength = $script:PackageDir.TrimEnd('\').Length + 1

	foreach ($file in (Get-ChildItem -LiteralPath $windowRoot -Recurse -File | Sort-Object FullName)) {
		$relativePath = $file.FullName.Substring($prefixLength).Replace('\', '/')
		$lineNumber = 0

		foreach ($line in [System.IO.File]::ReadAllLines($file.FullName, $Utf8NoBom)) {
			$lineNumber++

			if ($line -match $StreamLinePattern) {
				[void]$streamLines.Add("${relativePath}:${lineNumber}:$line")
			}
		}
	}

	[System.IO.File]::WriteAllText((Join-Path $script:PackageDir 'metadata\stream-lines.txt'), (($streamLines -join "`n") + "`n"), $Utf8NoBom)
	Add-CollectionStatus -Item 'stream-lines' -Status 'collected' -Detail "$($streamLines.Count) 行"
}

# 获取时段内日志出现的会话、配对、设备与 Moonlight 客户端标识，供两端证据包互相对照
function Save-CorrelationIds {
	$windowRoot = Join-Path $script:PackageDir $script:WindowDirName
	$foundIds = New-Object System.Collections.ArrayList

	foreach ($file in (Get-ChildItem -LiteralPath $windowRoot -Recurse -File)) {

		foreach ($match in [regex]::Matches([System.IO.File]::ReadAllText($file.FullName, $Utf8NoBom), '(?:session_id|sessionID|pairing_id|device_id|deviceId|uniqueid)=[A-Za-z0-9-]+')) {

			if (-not $foundIds.Contains($match.Value)) {
				[void]$foundIds.Add($match.Value)
			}
		}
	}

	$foundIds.Sort([System.StringComparer]::Ordinal)

	foreach ($foundId in $foundIds) {
		[void]$script:CorrelationIds.Add($foundId)
	}
}

# 读取连接记录 connection-records.json 并脱敏写入包内，来源 apps/host-service/internal/records 的 FileName
function Save-ConnectionRecords {
	$recordsPath = Join-Path $script:DataDir 'connection-records.json'

	if (-not (Test-Path -LiteralPath $recordsPath)) {
		Add-CollectionStatus -Item 'connection-records' -Status 'missing' -Path $recordsPath -Detail '文件不存在'

		return
	}

	try {
		$recordsText = Read-SharedText -Path $recordsPath
	} catch {
		Add-CollectionStatus -Item 'connection-records' -Status 'unreadable' -Path $recordsPath -Detail (Get-UnreadableReason -ErrorText $_.Exception.Message)

		return
	}

	Write-RedactedText -Path (Join-Path $script:PackageDir 'metadata\connection-records.json') -Lines ($recordsText -split "`r?`n")
	Add-CollectionStatus -Item 'connection-records' -Status 'collected' -Path $recordsPath -Detail 'started_at_unix_ms 为毫秒时间戳，direction 1 为本机控制、2 为本机被控，link 1 直连、2 中继、3 局域网，result 1 只表示连接申请成功'
}

# 采集显示器、网络接口与时钟偏差概况，输出前按日志规则脱敏且不含 MAC 地址与显示器序列号
function Save-SystemOverview {
	$systemDir = Join-Path $script:PackageDir 'system'
	[void](New-Item -ItemType Directory -Force -Path $systemDir)

	$osLines = New-Object System.Collections.ArrayList
	[void]$osLines.Add([Environment]::OSVersion.VersionString)
	[void]$osLines.Add("architecture $env:PROCESSOR_ARCHITECTURE")

	try {
		$osInfo = Get-CimInstance -ClassName Win32_OperatingSystem -ErrorAction Stop
		[void]$osLines.Add("$($osInfo.Caption) $($osInfo.Version) build $($osInfo.BuildNumber)")
	} catch {
		[void]$osLines.Add("Win32_OperatingSystem 读取失败：$($_.Exception.Message)")
	}

	Write-RedactedText -Path (Join-Path $systemDir 'os.txt') -Lines $osLines
	Add-CollectionStatus -Item 'system:os' -Status 'collected'

	$displayLines = New-Object System.Collections.ArrayList

	try {
		foreach ($controller in (Get-CimInstance -ClassName Win32_VideoController -ErrorAction Stop)) {
			[void]$displayLines.Add("adapter `"$($controller.Name)`" driver $($controller.DriverVersion) mode $($controller.CurrentHorizontalResolution)x$($controller.CurrentVerticalResolution) @ $($controller.CurrentRefreshRate) Hz status $($controller.Status)")
		}

		Add-Type -AssemblyName System.Windows.Forms -ErrorAction Stop

		foreach ($screen in [System.Windows.Forms.Screen]::AllScreens) {
			[void]$displayLines.Add("screen $($screen.DeviceName) primary=$($screen.Primary) bounds=$($screen.Bounds.Width)x$($screen.Bounds.Height)+$($screen.Bounds.X)+$($screen.Bounds.Y) bits=$($screen.BitsPerPixel)")
		}

		Write-RedactedText -Path (Join-Path $systemDir 'displays.txt') -Lines $displayLines
		Add-CollectionStatus -Item 'system:displays' -Status 'collected' -Detail 'Win32_VideoController 与 Screen.AllScreens，不含显示器序列号；串流时实际捕获的显示器看 stream-lines.txt 与 Sunshine 日志'
	} catch {
		Write-RedactedText -Path (Join-Path $systemDir 'displays.txt') -Lines $displayLines
		Add-CollectionStatus -Item 'system:displays' -Status 'failed' -Detail $_.Exception.Message
	}

	$networkLines = New-Object System.Collections.ArrayList

	try {
		foreach ($adapter in (Get-NetAdapter -ErrorAction Stop | Sort-Object Name)) {
			[void]$networkLines.Add("adapter `"$($adapter.Name)`" `"$($adapter.InterfaceDescription)`" status $($adapter.Status) speed $($adapter.LinkSpeed) mtu $($adapter.MtuSize)")
		}

		foreach ($address in (Get-NetIPAddress -ErrorAction Stop | Sort-Object InterfaceAlias, AddressFamily)) {
			[void]$networkLines.Add("address `"$($address.InterfaceAlias)`" $($address.AddressFamily) $($address.IPAddress)/$($address.PrefixLength) $($address.AddressState)")
		}

		Write-RedactedText -Path (Join-Path $systemDir 'network-interfaces.txt') -Lines $networkLines
		Add-CollectionStatus -Item 'system:network-interfaces' -Status 'collected' -Detail 'Get-NetAdapter 与 Get-NetIPAddress，不含 MAC，地址已脱敏'
	} catch {
		Write-RedactedText -Path (Join-Path $systemDir 'network-interfaces.txt') -Lines $networkLines
		Add-CollectionStatus -Item 'system:network-interfaces' -Status 'failed' -Detail $_.Exception.Message
	}

	$clockLines = New-Object System.Collections.ArrayList
	[void]$clockLines.Add("local $([DateTimeOffset]::Now.ToString('yyyy-MM-dd HH:mm:ss zzz'))")
	[void]$clockLines.Add("utc $([DateTime]::UtcNow.ToString('yyyy-MM-dd HH:mm:ss'))")

	if ($env:DESKLINK_EVIDENCE_SKIP_CLOCK_PROBE -eq '1') {
		Add-CollectionStatus -Item 'system:clock-offset' -Status 'skipped' -Detail 'DESKLINK_EVIDENCE_SKIP_CLOCK_PROBE=1'
	} else {
		$offsetLine = $null

		foreach ($line in (& w32tm.exe /stripchart "/computer:$ClockReferenceServer" /samples:1 /dataonly 2>$null)) {

			if ($line -match '^\d{2}:\d{2}:\d{2}, ') {
				$offsetLine = $line
			}
		}

		if ($null -eq $offsetLine) {
			Add-CollectionStatus -Item 'system:clock-offset' -Status 'failed' -Path $ClockReferenceServer -Detail 'w32tm 不可用或网络不通，两端日志对齐时按 README 的方法换算'
		} else {
			[void]$clockLines.Add("w32tm $ClockReferenceServer $offsetLine")
			Add-CollectionStatus -Item 'system:clock-offset' -Status 'collected' -Path $ClockReferenceServer -Detail 'clock.txt 的 w32tm 行逗号后为本机相对时间服务器的偏差'
		}
	}

	Write-RedactedText -Path (Join-Path $systemDir 'clock.txt') -Lines $clockLines
}

# 采集端口监听与连接快照：按 DeskLink、Sunshine、Moonlight 进程过滤，地址按日志规则脱敏
function Save-NetworkSnapshot {
	$networkDir = Join-Path $script:PackageDir 'network'
	[void](New-Item -ItemType Directory -Force -Path $networkDir)
	$snapshotLines = New-Object System.Collections.ArrayList
	[void]$snapshotLines.Add("Protocol`tLocalAddress`tLocalPort`tRemoteAddress`tRemotePort`tState`tPID")

	try {
		foreach ($connection in (Get-NetTCPConnection -ErrorAction Stop)) {

			if ($script:ProcessIds -notcontains [int]$connection.OwningProcess) {
				continue
			}

			[void]$snapshotLines.Add("TCP`t$($connection.LocalAddress)`t$($connection.LocalPort)`t$($connection.RemoteAddress)`t$($connection.RemotePort)`t$($connection.State)`t$($connection.OwningProcess)")
		}

		foreach ($endpoint in (Get-NetUDPEndpoint -ErrorAction Stop)) {

			if ($script:ProcessIds -notcontains [int]$endpoint.OwningProcess) {
				continue
			}

			[void]$snapshotLines.Add("UDP`t$($endpoint.LocalAddress)`t$($endpoint.LocalPort)`t`t`t`t$($endpoint.OwningProcess)")
		}

		Write-RedactedText -Path (Join-Path $networkDir 'connections.txt') -Lines $snapshotLines
		Add-CollectionStatus -Item 'network:connections' -Status 'collected' -Detail '按进程 PID 过滤 Get-NetTCPConnection 与 Get-NetUDPEndpoint'
	} catch {
		Add-CollectionStatus -Item 'network:connections' -Status 'failed' -Detail $_.Exception.Message
	}

	$ports = New-Object System.Collections.ArrayList

	foreach ($base in @($script:SunshinePort, $StandardBase)) {

		if ($null -eq $base) {
			continue
		}

		foreach ($offset in @(-5, 0, 1, 21, 9, 10, 11)) {
			[void]$ports.Add([string]($base + $offset))
		}
	}

	[void]$ports.Add([string]$TailnetApiPort)
	$netstatLines = New-Object System.Collections.ArrayList

	foreach ($line in (& netstat.exe -ano 2>$null)) {

		foreach ($port in $ports) {

			if ($line -match (':' + $port + '\s')) {
				[void]$netstatLines.Add($line)

				break
			}
		}
	}

	Write-RedactedText -Path (Join-Path $networkDir 'netstat-ports.txt') -Lines $netstatLines
	Add-CollectionStatus -Item 'network:netstat' -Status 'collected' -Detail ('按端口过滤：' + ($ports -join ' '))
	Add-CollectionStatus -Item 'tailnet-status' -Status 'skipped' -Detail 'DeskLink 内嵌 tsnet，没有本地命令可查询 tailnet 状态；需要时在界面导出诊断包'
}

# 把对象写成无 BOM 的 UTF-8 JSON 文件
function Write-JsonFile {
	param(
		[string]$RelativePath,
		$Value
	)

	$path = Join-Path $script:PackageDir $RelativePath
	[System.IO.File]::WriteAllText($path, (ConvertTo-Json -InputObject $Value -Depth 8), $Utf8NoBom)
}

# 写出 metadata 目录下的 JSON 文件
function Save-Metadata {
	$offset = [DateTimeOffset]::Now.ToString('zzz')

	Write-JsonFile -RelativePath 'metadata\source-files.json' -Value $script:SourceEntries
	Write-JsonFile -RelativePath 'metadata\window-summary.json' -Value ([ordered]@{
		window_start = $script:WindowStartText
		window_end = $script:WindowEndText
		utc_offset = $offset
		rule = '按行首时间戳判断，没有时间戳的续行归入前一条；Moonlight 行首是进程启动后的相对时间，按文件名时间戳加相对时间换算'
		files = $script:WindowEntries
	})
	Write-JsonFile -RelativePath 'metadata\redaction.json' -Value ([ordered]@{
		redacted_parameters = $SensitiveParamNames
		placeholder = $RedactedValue
		pem_placeholder = $RedactedPem
		key_placeholder = $RedactedKey
		rule = '逐行替换不删行；按 packages/core/redact 规则脱敏 tskey 与 nodekey 等密钥串、邮箱、非回环 IP 末段、code/password/pin/token/credential/secret 字段值；另外替换 Moonlight 配对参数(name=value、name -- value、<name>value、--pin value)与全部 PEM 块'
		files = $script:RedactionEntries
	})
	Write-JsonFile -RelativePath 'metadata\versions-and-runtime.json' -Value ([ordered]@{
		install_dir = $script:InstallDir
		desktop_build_info_line = $script:DesktopBuildLine
		binaries = $script:BinaryEntries
		sunshine_delivery_markers = $script:MarkerEntries
		sunshine_log_version_line = $script:SunshineLogVersion
		sunshine_protocol_appversion = $script:SunshineProtocolVersion
		sunshine_protocol_appversion_note = 'serverinfo 的 appversion 是 GameStream 协议版本，不是 Sunshine 发行版本，发行版本看 sunshine_log_version_line'
		moonlight_log_version_line = $script:MoonlightLogVersion
		processes = $script:ProcessEntries
		services = $script:ServiceEntries
	})
	Write-JsonFile -RelativePath 'metadata\identifiers.json' -Value ([ordered]@{
		tailnet_node_line = $script:TailnetNodeLine
		tailnet_forward_line = $script:TailnetForwardLine
		window_correlation_ids = $script:CorrelationIds
		moonlight_client_uniqueid = $script:MoonlightClientUniqueId
		moonlight_client_uniqueid_source = $(if ($null -eq $script:MoonlightSettingsPath) { $null } else { "$($script:MoonlightSettingsPath) [General] uniqueid" })
		moonlight_saved_hosts = $script:HostEntries
		moonlight_saved_hosts_note = '这是本机 Moonlight 保存的对端主机标识，不是本机 Sunshine 主机 UUID'
		sunshine_host_uuid = $script:SunshineHostUuid
		sunshine_host_uuid_source = $(if ($null -eq $script:SunshinePort) { $null } else { "http://127.0.0.1:$($script:SunshinePort)/serverinfo uniqueid" })
		sunshine_http_port = $script:SunshinePort
		sunshine_http_port_source = $script:SunshinePortSource
	})
	Write-JsonFile -RelativePath 'metadata\collection-status.json' -Value ([ordered]@{
		collected_at = [DateTimeOffset]::Now.ToString('yyyy-MM-ddTHH:mm:sszzz')
		platform = 'Windows'
		system_version = [Environment]::OSVersion.VersionString
		hostname = $script:HostLabel
		user = [Environment]::UserName
		is_elevated = (Test-IsElevated)
		elevation_hint = '脚本不需要管理员权限；读不到的项状态为 unreadable 并已跳过，需要时可在管理员 PowerShell 中重新运行'
		window_start = $script:WindowStartText
		window_end = $script:WindowEndText
		items = $script:StatusEntries
	})
}

# 写出中文 README.txt，说明包内容与如何对照另一端
function Save-Readme {
	$clientUniqueId = $(if ($null -eq $script:MoonlightClientUniqueId) { '未取得' } else { $script:MoonlightClientUniqueId })
	$hostUuid = $(if ($null -eq $script:SunshineHostUuid) { '未取得' } else { $script:SunshineHostUuid })
	$elevatedText = $(if (Test-IsElevated) { '是' } else { '否' })
	$offset = [DateTimeOffset]::Now.ToString('zzz')
	$readmeLines = @(
		'DeskLink Windows 实机证据包',
		"主机：$($script:HostLabel)",
		"目标时段：$($script:WindowStartText) 至 $($script:WindowEndText)（本机时区 UTC$offset）",
		"采集时间：$((Get-Date).ToString($WindowTimeFormat))，采集用户：$([Environment]::UserName)，管理员：$elevatedText",
		'',
		'标识速查',
		"本机 Moonlight 客户端 uniqueid：$clientUniqueId",
		"本机 Sunshine 主机 UUID：$hostUuid",
		'Moonlight 保存的对端主机 UUID 见 metadata/identifiers.json 的 moonlight_saved_hosts。',
		'',
		'目录说明',
		"1. $($script:WindowDirName)/：各日志在目标时段内的记录(已脱敏)，按分类分目录；没有时间戳的续行归入前一条，空文件表示时段内没有记录。包内不含时段外的日志。",
		'2. network/：DeskLink、Sunshine、Moonlight 进程的端口监听与连接快照，地址已脱敏。',
		'3. system/：系统版本、显示器、网络接口(不含 MAC，地址已脱敏)与时钟偏差。',
		'4. metadata/：',
		'   collection-status.json  每一项的采集结果，缺失、读不到或跳过的项写明原因',
		'   source-files.json       原始日志路径、大小、修改时间与原文件 SHA-256',
		'   window-summary.json     每个日志在时段内的记录数、行数、首末条时间',
		'   redaction.json          每个文件的替换次数与行数核对',
		'   versions-and-runtime.json  程序路径、文件版本、提交号、tailscale.com 版本、SHA-256、进程与服务状态',
		'   stream-lines.txt        时段内 Sunshine 与 Moonlight 的串流参数行，带包内文件与行号',
		'   connection-records.json 连接记录(已脱敏)，未提权读不到时在 collection-status.json 写明',
		'   identifiers.json        tailnet 节点名、时段内的会话与配对标识、Moonlight 客户端 uniqueid、保存的对端主机、本机 Sunshine 主机 UUID',
		'   buildinfo/              Go 程序内嵌的版本、提交号与 tailscale.com 版本',
		'   sunshine-delivery/      Sunshine 交付标记 desklink-sunshine.json 原样副本(存在时)',
		'5. SHA256SUMS.txt：包内各文件的 SHA-256。',
		'',
		'脱敏说明',
		"按 packages/core/redact 规则：tskey 与 nodekey 等密钥串替换为 $RedactedKey，邮箱只留首字符与域名，非回环 IP 末段替换为 x，code、password、pin、token、credential、secret 字段值替换为 $RedactedValue。",
		"另外替换 Moonlight 配对与串流参数($SensitiveParamNames)的值为 $RedactedValue，PEM 块每行替换为 $RedactedPem；保留参数名、uniqueid、请求 uuid、phrase、devicename、设备名与端口。",
		'未采集 Moonlight.ini 全文、私钥、证书正文、令牌与 PIN；原始未脱敏日志不在包内。',
		'',
		'如何对照另一端',
		'1. 本机 Moonlight 客户端 uniqueid 应出现在对端 Sunshine 日志的配对请求与已配对客户端中。',
		'2. 对端 Moonlight 保存的主机 UUID 应等于本机 Sunshine 主机 UUID；不相等说明对端连到了旧主机或本机 Sunshine 标识已变化。',
		'3. 两端用同一目标时段采集，按本地时间对齐；两端时区不同时按 utc_offset 换算，两端时钟偏差见 system/clock.txt。',
		'4. Moonlight 日志行首是进程启动后的相对时间，起点取自文件名时间戳，见 window-summary.json 的 moonlight_base_time。',
		'5. Sunshine 发行版本看 sunshine_log_version_line，serverinfo 的 appversion 只是协议版本。',
		'6. 时段内的 session_id、pairing_id、device_id 与 uniqueid 汇总在 identifiers.json 的 window_correlation_ids，同一会话在两端应出现相同的 session_id。',
		'7. 串流参数行(分辨率、帧率、编码器、码率、包大小、解码器)汇总在 metadata/stream-lines.txt，每行前缀为包内文件与行号。'
	)

	[System.IO.File]::WriteAllText((Join-Path $script:PackageDir 'README.txt'), (($readmeLines -join "`r`n") + "`r`n"), $Utf8NoBom)
}

# 获取包内全部文件的相对路径，路径分隔符统一为 /
function Get-PackageFiles {
	$relativePaths = New-Object System.Collections.ArrayList
	$prefixLength = $script:PackageDir.TrimEnd('\').Length + 1

	foreach ($file in (Get-ChildItem -LiteralPath $script:PackageDir -Recurse -File)) {
		[void]$relativePaths.Add($file.FullName.Substring($prefixLength).Replace('\', '/'))
	}

	$relativePaths.Sort([System.StringComparer]::Ordinal)

	return ,$relativePaths
}

# 生成 SHA256SUMS.txt，覆盖包内除自身外的全部文件
function Save-Checksums {
	$checksumLines = New-Object System.Collections.ArrayList

	foreach ($relativePath in (Get-PackageFiles)) {

		if ($relativePath -eq 'SHA256SUMS.txt') {
			continue
		}

		$fullPath = Join-Path $script:PackageDir ($relativePath -replace '/', '\')
		[void]$checksumLines.Add("$(Get-FileSha256 -Path $fullPath)  $relativePath")
	}

	[System.IO.File]::WriteAllText((Join-Path $script:PackageDir 'SHA256SUMS.txt'), (($checksumLines -join "`n") + "`n"), $Utf8NoBom)
}

# 打包 zip，条目名统一使用 / 分隔，macOS 与 Linux 解压时目录结构不变
function New-EvidenceArchive {
	param([string]$ZipPath)

	Add-Type -AssemblyName System.IO.Compression
	Add-Type -AssemblyName System.IO.Compression.FileSystem

	if (Test-Path -LiteralPath $ZipPath) {
		Remove-Item -LiteralPath $ZipPath -Force
	}

	$zipStream = New-Object System.IO.FileStream($ZipPath, [System.IO.FileMode]::CreateNew)

	try {
		$archive = New-Object System.IO.Compression.ZipArchive($zipStream, [System.IO.Compression.ZipArchiveMode]::Create)

		try {
			foreach ($relativePath in (Get-PackageFiles)) {
				$fullPath = Join-Path $script:PackageDir ($relativePath -replace '/', '\')
				[void][System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $fullPath, "$($script:PackageName)/$relativePath", [System.IO.Compression.CompressionLevel]::Optimal)
			}
		} finally {
			$archive.Dispose()
		}
	} finally {
		$zipStream.Dispose()
	}
}

# 校验并换算采集时段
function Initialize-Window {
	$culture = [System.Globalization.CultureInfo]::InvariantCulture
	$endTime = Get-Date

	if ($End -ne '') {

		try {
			$endTime = [datetime]::ParseExact($End, $WindowTimeFormat, $culture)
		} catch {
			throw "-End 格式应为 YYYY-MM-DD HH:MM:SS：$End"
		}
	}

	if ($Minutes -lt 0) {
		throw "-Minutes 应为正整数：$Minutes"
	}

	if ($Minutes -gt 0 -and $Start -ne '') {
		throw '-Start 与 -Minutes 只能给一个'
	}

	$windowMinutes = $DefaultWindowMinutes

	if ($Minutes -gt 0) {
		$windowMinutes = $Minutes
	}

	$startTime = $endTime.AddMinutes(-$windowMinutes)

	if ($Start -ne '') {

		try {
			$startTime = [datetime]::ParseExact($Start, $WindowTimeFormat, $culture)
		} catch {
			throw "-Start 格式应为 YYYY-MM-DD HH:MM:SS：$Start"
		}
	}

	if ($startTime -ge $endTime) {
		throw "开始时间必须早于结束时间：$Start 至 $End"
	}

	$script:WindowStartText = $startTime.ToString($WindowTimeFormat)
	$script:WindowEndText = $endTime.ToString($WindowTimeFormat)
	$script:WindowLabel = $startTime.ToString('yyyyMMdd-HHmmss') + '-' + $endTime.ToString('yyyyMMdd-HHmmss')
	$script:WindowDirName = "window-$($script:WindowLabel)"
}

# 采集入口
function Invoke-EvidenceCollection {
	Initialize-Window

	$script:ProcessIds = New-Object System.Collections.ArrayList
	$script:DataDir = Join-Path $env:ProgramData 'DeskLink'
	$script:InstallDir = Get-InstallDir
	$script:MoonlightConfigDir = Join-Path $env:APPDATA 'DeskLink\moonlight'
	$script:SunshineConfigText = $null
	$script:SunshineConfigPath = $null
	$script:SunshinePort = $null
	$script:SunshinePortSource = $null
	$script:SunshineHostUuid = $null
	$script:SunshineProtocolVersion = $null
	$script:SunshineLogVersion = $null
	$script:MoonlightLogVersion = $null
	$script:DesktopBuildLine = $null
	$script:TailnetNodeLine = $null
	$script:TailnetForwardLine = $null
	$script:MoonlightClientUniqueId = $null
	$script:MoonlightSettingsPath = $null
	$script:HostLabel = [regex]::Replace($env:COMPUTERNAME, '[^A-Za-z0-9._-]', '-')
	$script:PackageName = "DeskLink-Windows-evidence-$($script:HostLabel)-$($script:WindowLabel)"

	$outputDir = $Output

	if ($outputDir -eq '') {
		$outputDir = [Environment]::GetFolderPath('Desktop')
	}

	[void](New-Item -ItemType Directory -Force -Path $outputDir)
	$outputDir = (Resolve-Path -LiteralPath $outputDir).ProviderPath
	$workDir = Join-Path ([System.IO.Path]::GetTempPath()) ('desklink-evidence-' + [guid]::NewGuid().ToString('N'))
	$script:PackageDir = Join-Path $workDir $script:PackageName
	[void](New-Item -ItemType Directory -Force -Path (Join-Path $script:PackageDir 'metadata'))
	$script:RedactedDir = Join-Path $workDir 'redacted'
	[void](New-Item -ItemType Directory -Force -Path $script:RedactedDir)
	[void](New-Item -ItemType Directory -Force -Path (Join-Path $script:PackageDir $script:WindowDirName))

	try {
		Write-Host "采集时段：$($script:WindowStartText) 至 $($script:WindowEndText)"

		if (-not (Test-IsElevated)) {
			Write-Host '提示：当前未以管理员身份运行，读不到的项会跳过并写入 collection-status.json'
		}

		Read-SunshineConfig
		Save-AllLogs
		Save-VersionsAndRuntime
		Save-Identifiers
		Save-NetworkSnapshot
		Save-SystemOverview
		Save-StreamLines
		Save-CorrelationIds
		Save-ConnectionRecords
		Save-Metadata
		Save-Readme
		Save-Checksums

		$zipPath = Join-Path $outputDir "$($script:PackageName).zip"
		New-EvidenceArchive -ZipPath $zipPath
		Write-Host "证据包：$zipPath"
		Write-Host "SHA-256：$(Get-FileSha256 -Path $zipPath)"
	} finally {
		Remove-Item -LiteralPath $workDir -Recurse -Force -ErrorAction SilentlyContinue
	}
}

# 被测试脚本以点号加载时只定义函数，不执行采集
if ($MyInvocation.InvocationName -ne '.') {
	Invoke-EvidenceCollection
}
