#!/usr/bin/env bash
# 在 macOS 上按时间窗口只读采集 DeskLink、Sunshine、Moonlight 的版本、日志与系统概况并输出脱敏 zip
# 创建日期：2026-12-11
# 修改日期：2026-12-13

# 故意不用 set -e：单项采集失败要写入 collection-status 后继续，不能中断整个采集
set -uo pipefail

# 缺省采集时段：结束时间为当前时间，开始时间往前推这么多分钟
DEFAULT_WINDOW_MINUTES=30

# 替换文字：凭据与配对参数值、tskey 与 nodekey 等密钥串沿用 packages/core/redact 的写法，PEM 块统一替换
REDACTED_VALUE='***'
REDACTED_KEY='[已移除密钥]'
REDACTED_PEM='[已移除 PEM]'

# 需要替换值的配对与串流参数名，uniqueid、uuid、phrase、devicename 不在此列
SENSITIVE_PARAM_NAMES='salt|clientcert|clientchallenge|serverchallengeresp|clientpairingsecret|serverchallenge|pairingsecret|challengeresponse|plaincert|encodedcipher|rikey|rikeyid|pin'

# 系统路径前缀，只供测试指向临时目录，正常使用保持为空
EVIDENCE_ROOT="${DESKLINK_EVIDENCE_ROOT:-}"

# 服务日志目录，来源 packages/core/macdeploy Layout.LogDir 与 docs/modules/core/logging.md
SERVICE_LOG_DIR="${EVIDENCE_ROOT}/Library/Logs/DeskLink"

# 服务数据目录，来源 packages/core/macdeploy Layout.DataDir
SERVICE_DATA_DIR="${EVIDENCE_ROOT}/Library/Application Support/DeskLink"

# Sunshine 配置目录与用户会话运行目录，来源 macdeploy Layout.SunshineConfigDir 与 packages/core/sunshine Layout.withUserRuntime
SUNSHINE_CONFIG_DIR="${SERVICE_DATA_DIR}/sunshine"
SUNSHINE_RUNTIME_DIR="${SUNSHINE_CONFIG_DIR}/runtime"
SUNSHINE_CONFIG_FILE="${SUNSHINE_CONFIG_DIR}/sunshine.conf"

# 部署后的 Sunshine.app，来源 macdeploy Layout.SunshineAppBundle
DEPLOYED_SUNSHINE_APP="${SERVICE_DATA_DIR}/bin/Sunshine.app"

# desk-link 服务程序与安装记录，来源 macdeploy Layout.HelperBinary 与 Layout.InstallRecordFile
HELPER_BINARY="${EVIDENCE_ROOT}/Library/PrivilegedHelperTools/com.desklink.core"
INSTALL_RECORD_FILE="${SERVICE_DATA_DIR}/install.json"

# 安装记录缺失时查找的应用包位置
DEFAULT_APP_BUNDLE="${EVIDENCE_ROOT}/Applications/DeskLink.app"

# launchd 标签，来源 macdeploy CoreLabel 与 SunshineLabel
CORE_LABEL='com.desklink.core'
SUNSHINE_LABEL='com.desklink.sunshine'

# Sunshine 候选基准端口，来源 packages/core/ports 的 FirstCandidateBase、CandidateStep、CandidateCount 与 StandardBase
FIRST_CANDIDATE_BASE=41989
CANDIDATE_STEP=100
CANDIDATE_COUNT=20
STANDARD_BASE=47989

# desk-link tailnet 接口监听端口，来源服务日志 "tailnet 接口已开始监听"
TAILNET_API_PORT=47980

# 读取 serverinfo 的超时秒数
SERVERINFO_TIMEOUT_SECONDS=2

# 串流参数行：Sunshine 会话的捕获、编码与码率行，Moonlight 的视频格式、码率、包大小、垂直同步与解码器行
STREAM_LINE_PATTERN='Display refresh rate|Desktop resolution|Requested frame rate|Creating encoder|Streaming bitrate is|Minimum FPS target set to|New streaming session started|CLIENT CONNECTED|CLIENT DISCONNECTED|SCCapture stream configured|Configuring selected display|Video stream is|Video bitrate|Using custom packet size|V-sync|video decoder chosen'

# 测量与网络时间服务器时钟偏差的服务器与超时秒数，两端日志按本地时间对齐时需要这个偏差
CLOCK_REFERENCE_SERVER='time.apple.com'
CLOCK_PROBE_TIMEOUT_SECONDS=3

# 制表符，用于匹配 Go 内嵌构建信息中以制表符分隔的字段
TAB_CHAR=$'\t'

# 显示用法
print_usage() {
	cat <<'USAGE'
用法: bash collect-evidence-macos.sh [--start "YYYY-MM-DD HH:MM:SS"] [--end "YYYY-MM-DD HH:MM:SS"] [--minutes N] [--output <目录>]
  --start    时段开始，本地时间，不能与 --minutes 同时使用
  --end      时段结束，本地时间，缺省为当前时间
  --minutes  时段为结束时间前 N 分钟，未给 --start 与 --minutes 时为 30
  --output   zip 输出目录，缺省为当前用户桌面
脚本只读，不需要管理员权限；读不到的项写入 metadata/collection-status.json 并跳过。
USAGE
}

# 输出 JSON 字符串字面量，转义反斜杠、双引号、制表符与换行并删除其余控制字符
json_string() {
	local text="$1"

	text="${text//\\/\\\\}"
	text="${text//\"/\\\"}"
	text="${text//$'\t'/\\t}"
	text="${text//$'\r'/\\r}"
	text="${text//$'\n'/\\n}"
	printf '"%s"' "$(printf '%s' "${text}" | LC_ALL=C tr -d '\000-\010\013\014\016-\037')"
}

# 值为空时输出 null，否则输出 JSON 字符串
json_nullable() {

	if [ -z "$1" ]; then
		printf 'null'
	else
		json_string "$1"
	fi
}

# 值为纯数字时原样输出，否则输出 null
json_number() {

	if [[ "$1" =~ ^-?[0-9]+$ ]]; then
		printf '%s' "$1"
	else
		printf 'null'
	fi
}

# 以逗号连接参数输出 JSON 数组
json_array() {
	local is_first=1
	local element

	printf '['

	for element in "$@"; do

		if [ "${is_first}" -eq 0 ]; then
			printf ','
		fi

		printf '\n  %s' "${element}"
		is_first=0
	done

	if [ "${is_first}" -eq 0 ]; then
		printf '\n'
	fi

	printf ']'
}

# 把本地时间文本转换为秒级时间戳，格式不符时返回非 0
convert_text_to_epoch() {
	local text="$1"

	if [[ ! "${text}" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}\ [0-9]{2}:[0-9]{2}:[0-9]{2}$ ]]; then
		return 1
	fi

	if date -j -f '%Y-%m-%d %H:%M:%S' "${text}" '+%s' 2>/dev/null; then
		return 0
	fi

	date -d "${text}" '+%s' 2>/dev/null
}

# 把秒级时间戳转换为本地时间文本，格式由第二个参数指定
convert_epoch_to_text() {
	local epoch="$1"
	local format="$2"

	if date -r "${epoch}" "+${format}" 2>/dev/null; then
		return 0
	fi

	date -d "@${epoch}" "+${format}" 2>/dev/null
}

# 获取文件修改时间的秒级时间戳，先试 GNU stat 再用 BSD stat
get_file_mtime() {

	if stat -c '%Y' "$1" >/dev/null 2>&1; then
		stat -c '%Y' "$1"
		return 0
	fi

	stat -f '%m' "$1" 2>/dev/null
}

# 获取文件字节数，先试 GNU stat 再用 BSD stat
get_file_size() {

	if stat -c '%s' "$1" >/dev/null 2>&1; then
		stat -c '%s' "$1"
		return 0
	fi

	stat -f '%z' "$1" 2>/dev/null
}

# 计算文件 SHA-256，读取失败时输出空
get_file_sha256() {
	local file_path="$1"

	if command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "${file_path}" 2>/dev/null | awk '{ print $1 }'
		return 0
	fi

	sha256sum "${file_path}" 2>/dev/null | awk '{ print $1 }'
}

# 统计文件行数，最后一行没有换行也计入
count_file_lines() {
	awk 'END { print NR }' "$1" 2>/dev/null
}

# 逐行脱敏日志，规则对齐 packages/core/redact 并另外替换配对参数与 PEM 块，标准输出打印替换次数
redact_log_file() {
	local source_path="$1"
	local output_path="$2"

	: >"${output_path}"
	awk -v names="${SENSITIVE_PARAM_NAMES}" -v pem_placeholder="${REDACTED_PEM}" -v key_placeholder="${REDACTED_KEY}" -v output_path="${output_path}" '
		function is_word_char(char) {
			return char ~ /[A-Za-z0-9_]/
		}

		function redact_pattern(text, pattern, separator,    result, matched, prefix_char, separator_index, head, value) {
			result = ""

			while (match(text, pattern)) {
				matched = substr(text, RSTART, RLENGTH)
				prefix_char = ""

				if (RSTART > 1) {
					prefix_char = substr(text, RSTART - 1, 1)
				}

				result = result substr(text, 1, RSTART - 1)
				text = substr(text, RSTART + RLENGTH)

				if (is_word_char(prefix_char)) {
					result = result matched
					continue
				}

				separator_index = index(matched, separator)
				head = substr(matched, 1, separator_index + length(separator) - 1)
				value = substr(matched, separator_index + length(separator))

				if (value == "" || value == placeholder) {
					result = result matched
					continue
				}

				result = result head placeholder
				replaced++
			}

			return result text
		}

		function redact_inline_pem(text,    result, begin_index, rest, end_index, after_end, close_index) {
			result = ""

			while ((begin_index = index(text, "-----BEGIN ")) > 0) {
				result = result substr(text, 1, begin_index - 1) pem_placeholder
				rest = substr(text, begin_index)
				end_index = index(rest, "-----END ")
				replaced++

				if (end_index == 0) {
					in_pem = 1
					return result
				}

				after_end = substr(rest, end_index + 9)
				close_index = index(after_end, "-----")

				if (close_index == 0) {
					text = ""
				} else {
					text = substr(after_end, close_index + 5)
				}
			}

			return result text
		}

		function redact_secret_keys(text,    result, lowered, matched) {
			result = ""
			lowered = tolower(text)

			while (match(lowered, secret_key_pattern)) {
				matched = substr(text, RSTART, RLENGTH)

				if (RSTART > 1 && is_word_char(substr(text, RSTART - 1, 1))) {
					result = result substr(text, 1, RSTART - 1 + RLENGTH)
				} else {
					result = result substr(text, 1, RSTART - 1) key_placeholder
					replaced++
				}

				text = substr(text, RSTART + RLENGTH)
				lowered = substr(lowered, RSTART + RLENGTH)
			}

			return result text
		}

		function redact_emails(text,    result, matched, at_index) {
			result = ""

			while (match(text, email_pattern)) {
				matched = substr(text, RSTART, RLENGTH)
				at_index = index(matched, "@")
				result = result substr(text, 1, RSTART - 1) substr(matched, 1, 1) "***" substr(matched, at_index)
				text = substr(text, RSTART + RLENGTH)
				replaced++
			}

			return result text
		}

		function is_valid_ipv4(address,    octets, octet_count, octet_index, octet) {
			octet_count = split(address, octets, ".")

			if (octet_count != 4) {
				return 0
			}

			for (octet_index = 1; octet_index <= 4; octet_index++) {
				octet = octets[octet_index]

				if (length(octet) < 1 || length(octet) > 3 || octet + 0 > 255) {
					return 0
				}

				if (length(octet) > 1 && substr(octet, 1, 1) == "0") {
					return 0
				}
			}

			return 1
		}

		function redact_ipv4(text,    result, matched, before_char, after_char, last_dot) {
			result = ""

			while (match(text, /[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+/)) {
				matched = substr(text, RSTART, RLENGTH)
				before_char = (RSTART > 1) ? substr(text, RSTART - 1, 1) : ""
				after_char = substr(text, RSTART + RLENGTH, 1)
				result = result substr(text, 1, RSTART - 1)
				text = substr(text, RSTART + RLENGTH)

				if (is_word_char(before_char) || is_word_char(after_char) || !is_valid_ipv4(matched) || matched ~ /^127\./) {
					result = result matched
					continue
				}

				last_dot = match(matched, /\.[0-9]+$/)
				result = result substr(matched, 1, last_dot) "x"
				replaced++
			}

			return result text
		}

		function is_valid_ipv6(address,    double_index, groups, group_count, group_index, group, empty_count) {
			double_index = index(address, "::")

			if (double_index > 0 && index(substr(address, double_index + 2), "::") > 0) {
				return 0
			}

			if (double_index == 0 && (substr(address, 1, 1) == ":" || substr(address, length(address), 1) == ":")) {
				return 0
			}

			group_count = split(address, groups, ":")
			empty_count = 0

			for (group_index = 1; group_index <= group_count; group_index++) {
				group = groups[group_index]

				if (group == "") {
					empty_count++
					continue
				}

				if (length(group) > 4 || group !~ /^[0-9A-Fa-f]+$/) {
					return 0
				}
			}

			if (double_index == 0) {
				return group_count == 8
			}

			return group_count - empty_count <= 7
		}

		function is_special_ipv6(address,    groups, group_count, group_index, nonzero_count, last_nonzero) {
			group_count = split(address, groups, ":")
			nonzero_count = 0
			last_nonzero = ""

			for (group_index = 1; group_index <= group_count; group_index++) {

				if (groups[group_index] != "" && groups[group_index] !~ /^0+$/) {
					nonzero_count++
					last_nonzero = group_index
				}
			}

			if (nonzero_count == 0) {
				return 1
			}

			return nonzero_count == 1 && last_nonzero == group_count && groups[group_count] ~ /^0*1$/
		}

		function redact_ipv6_candidate(candidate,    prefix, suffix, core, last_colon) {
			if (gsub(/:/, ":", candidate) < 2) {
				return candidate
			}

			prefix = ""
			suffix = ""
			core = candidate

			if (substr(core, 1, 1) == ":" && substr(core, 1, 2) != "::") {
				prefix = ":"
				core = substr(core, 2)
			}

			if (substr(core, length(core), 1) == ":" && substr(core, length(core) - 1, 2) != "::") {
				suffix = ":"
				core = substr(core, 1, length(core) - 1)
			}

			if (!is_valid_ipv6(core)) {
				return candidate
			}

			last_colon = match(core, /:[0-9A-Fa-f]*$/)

			if (is_special_ipv6(core)) {
				return candidate
			}

			replaced++

			return prefix substr(core, 1, last_colon) "x" suffix
		}

		function redact_ipv6(text,    result, candidate, run_end) {
			result = ""

			while (match(text, /[0-9A-Fa-f:]+/)) {
				result = result substr(text, 1, RSTART - 1)
				run_end = RSTART + RLENGTH

				if (substr(text, run_end, 1) == "x") {
					run_end++
				}

				candidate = substr(text, RSTART, run_end - RSTART)
				text = substr(text, run_end)
				result = result redact_ipv6_candidate(candidate)
			}

			return result text
		}

		function redact_credentials(text,    result, lowered, matched, value_start, value) {
			result = ""
			lowered = tolower(text)

			while (match(lowered, credential_pattern)) {
				matched = substr(text, RSTART, RLENGTH)
				result = result substr(text, 1, RSTART - 1)
				text = substr(text, RSTART + RLENGTH)
				lowered = substr(lowered, RSTART + RLENGTH)
				value_start = match(matched, /[:=][ \t]*/)
				value_start = RSTART + RLENGTH
				value = substr(matched, value_start)

				if (value == placeholder || value == "\"" placeholder "\"") {
					result = result matched
					continue
				}

				if (substr(value, 1, 1) == "\"") {
					result = result substr(matched, 1, value_start - 1) "\"" placeholder "\""
				} else {
					result = result substr(matched, 1, value_start - 1) placeholder
				}

				replaced++
			}

			return result text
		}

		function redact_line(line) {
			if (in_pem) {
				end_index = index(line, "-----END ")

				if (end_index == 0) {
					return pem_placeholder
				}

				after_end = substr(line, end_index + 9)
				close_index = index(after_end, "-----")
				in_pem = 0

				if (close_index == 0) {
					return pem_placeholder
				}

				line = pem_placeholder redact_inline_pem(substr(after_end, close_index + 5))
			} else {
				line = redact_inline_pem(line)
			}

			line = redact_secret_keys(line)

			if (index(line, "@") > 0) {
				line = redact_emails(line)
			}

			line = redact_ipv4(line)

			if (index(line, ":") > 0) {
				line = redact_ipv6(line)
			}

			line = redact_credentials(line)
			line = redact_pattern(line, query_pattern, "=")
			line = redact_pattern(line, debug_pattern, " -- ")
			line = redact_pattern(line, xml_pattern, ">")
			line = redact_pattern(line, flag_pattern, "--pin ")

			return line
		}

		BEGIN {
			replaced = 0
			in_pem = 0
			placeholder = "***"
			query_pattern = "(" names ")=[^&\"\047 \t<>]*"
			debug_pattern = "(" names ") -- [^ \t]*"
			xml_pattern = "<(" names ")>[^<]*"
			flag_pattern = "--pin [^ \t\"\047]*"
			secret_key_pattern = "tskey-[a-z0-9_-]+|(nodekey|privkey|mkey|discokey|machinekey):[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]*"
			email_pattern = "[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z][A-Za-z]+"
			credential_pattern = "(code|password|pin|token|credential|secret)\"?[ \t]*[:=][ \t]*(\"([^\"\\\\]|\\\\.)*\"|[^] \t,;&}]+)"
		}

		{
			line = $0
			line_end = ""

			if (substr(line, length(line), 1) == "\r") {
				line_end = "\r"
				line = substr(line, 1, length(line) - 1)
			}

			print redact_line(line) line_end > output_path
		}

		END {
			close(output_path)
			print replaced
		}
	' "${source_path}"
}

# 截取时段内的日志记录，没有时间戳的续行归入前一条记录
# 参数：来源文件、输出文件、开始与结束文本、开始与结束时间戳、Moonlight 日志起点时间戳(其他日志为空)
# 标准输出打印 "记录数<TAB>行数<TAB>首条时间<TAB>末条时间"，Moonlight 的时间以 @时间戳 表示
slice_log_window() {
	local source_path="$1"
	local output_path="$2"

	: >"${output_path}"
	awk -v start_text="$3" -v end_text="$4" -v start_epoch="$5" -v end_epoch="$6" -v base_epoch="$7" -v output_path="${output_path}" '
		BEGIN {
			is_in_window = 0
			records = 0
			lines = 0
			first_record = ""
			last_record = ""
		}

		{
			line = $0
			stamp = ""
			has_stamp = 0

			if (line ~ /^time=[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]/) {
				stamp = substr(line, 6, 10) " " substr(line, 17, 8)
				has_stamp = 1
				is_in_window = (stamp >= start_text && stamp <= end_text)
			} else if (line ~ /^\[[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]/) {
				stamp = substr(line, 2, 10) " " substr(line, 13, 8)
				has_stamp = 1
				is_in_window = (stamp >= start_text && stamp <= end_text)
			} else if (base_epoch != "" && line ~ /^[0-9][0-9]:[0-9][0-9]:[0-9][0-9] - /) {
				line_epoch = base_epoch + substr(line, 1, 2) * 3600 + substr(line, 4, 2) * 60 + substr(line, 7, 2)
				stamp = "@" line_epoch
				has_stamp = 1
				is_in_window = (line_epoch >= start_epoch + 0 && line_epoch <= end_epoch + 0)
			}

			if (has_stamp && is_in_window) {
				records++

				if (first_record == "") {
					first_record = stamp
				}

				last_record = stamp
			}

			if (is_in_window) {
				print $0 > output_path
				lines++
			}
		}

		END {
			close(output_path)
			printf "%d\t%d\t%s\t%s\n", records, lines, first_record, last_record
		}
	' "${source_path}"
}

# 把 slice_log_window 输出的时间转换为本地时间文本，@时间戳 换算，其余原样
format_record_time() {
	local stamp="$1"

	if [ -z "${stamp}" ]; then
		return 0
	fi

	if [ "${stamp#@}" != "${stamp}" ]; then
		convert_epoch_to_text "${stamp#@}" '%Y-%m-%d %H:%M:%S'
		return 0
	fi

	printf '%s' "${stamp}"
}

# 从 Moonlight 日志文件名解析进程起点时间戳，13 位为毫秒、10 位为秒，解析失败输出空
get_moonlight_base_epoch() {
	local file_name="$1"
	local digits

	digits=$(printf '%s' "${file_name}" | sed -n 's/^Moonlight-\(desklink-\)\{0,1\}\([0-9]*\)\.log$/\2/p')

	if [ "${#digits}" -eq 13 ]; then
		printf '%s' "${digits%???}"
	elif [ "${#digits}" -eq 10 ]; then
		printf '%s' "${digits}"
	fi
}

# 记录一项采集状态：项目、状态(collected/missing/unreadable/failed/skipped)、路径、说明
record_status() {
	STATUS_ENTRIES+=("{\"item\": $(json_string "$1"), \"status\": $(json_string "$2"), \"path\": $(json_nullable "$3"), \"detail\": $(json_nullable "$4")}")
}

# 读不到文件时给出的原因，非 root 运行时提示用 sudo 重新执行
explain_unreadable() {

	if [ "$(id -u)" -ne 0 ]; then
		printf '当前用户无读取权限，已跳过；需要这一项时可用 sudo 重新运行脚本'
	else
		printf '以 root 运行仍无法读取'
	fi
}

# 列出目录下名字符合正则的日志文件；目录不可列出时按固定文件名与轮转编号逐个探测
list_log_files() {
	local directory="$1"
	local name_regex="$2"
	local probe_base="$3"
	local file_path
	local file_name
	local rotation

	if [ -r "${directory}" ] && [ -x "${directory}" ]; then

		for file_path in "${directory}"/*; do
			file_name="${file_path##*/}"

			if [ -f "${file_path}" ] && [[ "${file_name}" =~ ${name_regex} ]]; then
				printf '%s\n' "${file_path}"
			fi
		done

		return 0
	fi

	if [ -z "${probe_base}" ]; then
		return 0
	fi

	if [ -e "${directory}/${probe_base}" ]; then
		printf '%s\n' "${directory}/${probe_base}"
	fi

	for rotation in 1 2 3 4 5 6 7 8 9; do

		if [ -e "${directory}/${probe_base}.${rotation}" ]; then
			printf '%s\n' "${directory}/${probe_base}.${rotation}"
		fi
	done
}

# 采集一个目录下的一类日志：脱敏副本放工作目录，包内只放时段内记录
# 参数：分类名、目录、文件名正则、目录不可列出时探测的文件名
collect_log_group() {
	local category="$1"
	local directory="$2"
	local name_regex="$3"
	local probe_base="$4"
	local file_list
	local file_path

	if [ ! -e "${directory}" ]; then
		record_status "logs:${category}" "missing" "${directory}" "目录不存在"
		return 0
	fi

	if [ ! -r "${directory}" ] || [ ! -x "${directory}" ]; then
		record_status "logs:${category}:directory" "unreadable" "${directory}" "目录不可列出，已按固定文件名探测；$(explain_unreadable)"
	fi

	file_list=$(list_log_files "${directory}" "${name_regex}" "${probe_base}")

	if [ -z "${file_list}" ]; then
		record_status "logs:${category}" "missing" "${directory}" "目录内没有匹配 ${name_regex} 的日志"
		return 0
	fi

	while IFS= read -r file_path; do
		collect_log_file "${category}" "${file_path}"
	done <<<"${file_list}"
}

# 采集单个日志文件：脱敏到工作目录、截取时段放入包内、记录来源、替换次数与时段摘要
collect_log_file() {
	local category="$1"
	local file_path="$2"
	local file_name="${file_path##*/}"
	local redacted_path="${REDACTED_DIR}/${category}/${file_name}"
	local window_relative="${WINDOW_DIR_NAME}/${category}/${file_name}"
	local base_epoch=""
	local replacement_count
	local summary
	local records
	local lines
	local first_record
	local last_record
	local source_lines
	local redacted_lines
	local mtime

	if [ ! -r "${file_path}" ]; then
		record_status "logs:${category}:${file_name}" "unreadable" "${file_path}" "$(explain_unreadable)"
		return 0
	fi

	mkdir -p "${REDACTED_DIR}/${category}" "${PACKAGE_DIR}/${WINDOW_DIR_NAME}/${category}"

	if [ "${category}" = "moonlight" ]; then
		base_epoch=$(get_moonlight_base_epoch "${file_name}")
	fi

	replacement_count=$(redact_log_file "${file_path}" "${redacted_path}")

	if [ ! -f "${redacted_path}" ]; then
		record_status "logs:${category}:${file_name}" "failed" "${file_path}" "脱敏副本写入失败"
		return 0
	fi

	summary=$(slice_log_window "${redacted_path}" "${PACKAGE_DIR}/${window_relative}" "${WINDOW_START_TEXT}" "${WINDOW_END_TEXT}" "${WINDOW_START_EPOCH}" "${WINDOW_END_EPOCH}" "${base_epoch}")
	IFS=$'\t' read -r records lines first_record last_record <<<"${summary}"
	first_record=$(format_record_time "${first_record}")
	last_record=$(format_record_time "${last_record}")
	source_lines=$(count_file_lines "${file_path}")
	redacted_lines=$(count_file_lines "${redacted_path}")
	mtime=$(get_file_mtime "${file_path}")

	SOURCE_ENTRIES+=("{\"category\": $(json_string "${category}"), \"name\": $(json_string "${file_name}"), \"source\": $(json_string "${file_path}"), \"size\": $(json_number "$(get_file_size "${file_path}")"), \"modified_at\": $(json_nullable "$(convert_epoch_to_text "${mtime}" '%Y-%m-%dT%H:%M:%S%z')"), \"sha256\": $(json_nullable "$(get_file_sha256 "${file_path}")"), \"package_window\": $(json_string "${window_relative}")}")
	WINDOW_ENTRIES+=("{\"category\": $(json_string "${category}"), \"name\": $(json_string "${file_name}"), \"records\": $(json_number "${records}"), \"lines\": $(json_number "${lines}"), \"first_record\": $(json_nullable "${first_record}"), \"last_record\": $(json_nullable "${last_record}"), \"moonlight_base_time\": $(json_nullable "$(if [ -n "${base_epoch}" ]; then convert_epoch_to_text "${base_epoch}" '%Y-%m-%d %H:%M:%S'; fi)")}")
	REDACTION_ENTRIES+=("{\"category\": $(json_string "${category}"), \"name\": $(json_string "${file_name}"), \"replacements\": $(json_number "${replacement_count}"), \"source_lines\": $(json_number "${source_lines}"), \"redacted_lines\": $(json_number "${redacted_lines}"), \"is_line_count_equal\": $(if [ "${source_lines}" = "${redacted_lines}" ]; then printf 'true'; else printf 'false'; fi)}")
	record_status "logs:${category}:${file_name}" "collected" "${file_path}" ""
}

# 采集全部日志：桌面端、后台服务、Sunshine 与 Moonlight
collect_logs() {
	# 桌面端日志目录来源 packages/core/logging DesktopLogDir
	collect_log_group "desktop" "${USER_HOME}/Library/Logs/DeskLink" '^desklink\.log(\.[0-9]+)?$' "desklink.log"

	# 服务日志 desk-link.log 与 launchd 输出 core.log、sunshine.log
	collect_log_group "service" "${SERVICE_LOG_DIR}" '^(desk-link\.log(\.[0-9]+)?|core\.log|sunshine\.log)$' "desk-link.log"

	# Sunshine 用户会话运行日志，未登记用户会话时写在配置目录
	collect_log_group "sunshine" "${SUNSHINE_RUNTIME_DIR}" '^sunshine\.log(\.[0-9]+)?$' "sunshine.log"

	if [ -e "${SUNSHINE_CONFIG_DIR}/sunshine.log" ]; then
		collect_log_group "sunshine-config-dir" "${SUNSHINE_CONFIG_DIR}" '^sunshine\.log(\.[0-9]+)?$' "sunshine.log"
	fi

	# Moonlight 配置目录来源 apps/desktop/internal/moonlight GetConfigDir，日志名为 Moonlight-<时间戳>.log
	collect_log_group "moonlight" "${MOONLIGHT_CONFIG_DIR}" '^Moonlight-[A-Za-z0-9-]+\.log$' ""
}

# 读取 Info.plist 中的字符串键，读取失败输出空
read_plist_value() {
	local plist_path="$1"
	local key="$2"

	if [ ! -r "${plist_path}" ]; then
		return 0
	fi

	if [ -x /usr/libexec/PlistBuddy ]; then
		/usr/libexec/PlistBuddy -c "Print :${key}" "${plist_path}" 2>/dev/null
		return 0
	fi

	awk -v key="${key}" '
		index($0, "<key>" key "</key>") { is_next = 1; next }
		is_next { gsub(/^[ \t]*<string>|<\/string>[ \t]*$/, ""); print; exit }
	' "${plist_path}"
}

# 读取应用包可执行文件路径，按 CFBundleExecutable 解析，缺失时取 Contents/MacOS 下第一个文件
resolve_bundle_executable() {
	local app_path="$1"
	local executable_name
	local candidate

	executable_name=$(read_plist_value "${app_path}/Contents/Info.plist" "CFBundleExecutable")

	if [ -n "${executable_name}" ] && [ -f "${app_path}/Contents/MacOS/${executable_name}" ]; then
		printf '%s' "${app_path}/Contents/MacOS/${executable_name}"
		return 0
	fi

	for candidate in "${app_path}/Contents/MacOS/"*; do

		if [ -f "${candidate}" ]; then
			printf '%s' "${candidate}"
			return 0
		fi
	done
}

# 从 Go 程序读取内嵌构建信息：DeskLink 版本、提交号、是否有未提交改动与 tailscale.com(tsnet) 版本，不需要安装 go
read_go_buildinfo() {
	LC_ALL=C grep -a -o -E "core/version\.Version=[A-Za-z0-9._+-]+|build${TAB_CHAR}vcs\.(revision|time|modified)=[^${TAB_CHAR}]+|dep${TAB_CHAR}tailscale\.com${TAB_CHAR}v[^${TAB_CHAR}]+" "$1" 2>/dev/null | LC_ALL=C sort -u
}

# 记录一个程序文件的路径、SHA-256、应用包版本与程序自报版本，Go 程序另外保存内嵌构建信息
# 参数：角色、程序路径、所属应用包路径(可空)、自报版本(可空)、是否为 Go 程序(1 或 0)
record_binary() {
	local role="$1"
	local binary_path="$2"
	local app_path="$3"
	local reported_version="$4"
	local is_go_binary="${5:-0}"
	local short_version=""
	local bundle_version=""
	local buildinfo_relative=""
	local build_version=""
	local vcs_revision=""
	local vcs_modified=""
	local tailscale_version=""

	if [ -z "${binary_path}" ] || [ ! -e "${binary_path}" ]; then
		record_status "binary:${role}" "missing" "${binary_path}" "程序不存在"
		return 0
	fi

	if [ -n "${app_path}" ]; then
		short_version=$(read_plist_value "${app_path}/Contents/Info.plist" "CFBundleShortVersionString")
		bundle_version=$(read_plist_value "${app_path}/Contents/Info.plist" "CFBundleVersion")
	fi

	if [ "${is_go_binary}" = "1" ] && [ -r "${binary_path}" ]; then
		mkdir -p "${PACKAGE_DIR}/metadata/buildinfo"
		read_go_buildinfo "${binary_path}" >"${PACKAGE_DIR}/metadata/buildinfo/${role}.txt"

		if [ -s "${PACKAGE_DIR}/metadata/buildinfo/${role}.txt" ]; then
			buildinfo_relative="metadata/buildinfo/${role}.txt"
			build_version=$(sed -n 's/^.*core\/version\.Version=//p' "${PACKAGE_DIR}/${buildinfo_relative}" | head -n 1)
			vcs_revision=$(sed -n 's/^build[[:space:]]vcs\.revision=//p' "${PACKAGE_DIR}/${buildinfo_relative}" | head -n 1)
			vcs_modified=$(sed -n 's/^build[[:space:]]vcs\.modified=//p' "${PACKAGE_DIR}/${buildinfo_relative}" | head -n 1)
			tailscale_version=$(sed -n 's/^dep[[:space:]]tailscale\.com[[:space:]]//p' "${PACKAGE_DIR}/${buildinfo_relative}" | head -n 1)
		else
			rm -f "${PACKAGE_DIR}/metadata/buildinfo/${role}.txt"
		fi
	fi

	BINARY_ENTRIES+=("{\"role\": $(json_string "${role}"), \"path\": $(json_string "${binary_path}"), \"sha256\": $(json_nullable "$(get_file_sha256 "${binary_path}")"), \"bundle_short_version\": $(json_nullable "${short_version}"), \"bundle_version\": $(json_nullable "${bundle_version}"), \"reported_version\": $(json_nullable "${reported_version}"), \"build_version\": $(json_nullable "${build_version}"), \"vcs_revision\": $(json_nullable "${vcs_revision}"), \"vcs_modified\": $(json_nullable "${vcs_modified}"), \"tailscale_version\": $(json_nullable "${tailscale_version}"), \"go_buildinfo\": $(json_nullable "${buildinfo_relative}")}")
	record_status "binary:${role}" "collected" "${binary_path}" ""
}

# 原样收录 Sunshine 交付标记 desklink-sunshine.json，查找应用包根、Contents 与 Contents/Resources
collect_delivery_marker() {
	local label="$1"
	local app_path="$2"
	local candidate
	local is_found=0

	for candidate in "${app_path}/desklink-sunshine.json" "${app_path}/Contents/desklink-sunshine.json" "${app_path}/Contents/Resources/desklink-sunshine.json" "${app_path%/*}/desklink-sunshine.json"; do

		if [ ! -f "${candidate}" ]; then
			continue
		fi

		is_found=1
		mkdir -p "${PACKAGE_DIR}/metadata/sunshine-delivery"

		if cp "${candidate}" "${PACKAGE_DIR}/metadata/sunshine-delivery/${label}-desklink-sunshine.json" 2>/dev/null; then
			MARKER_ENTRIES+=("{\"source\": $(json_string "${candidate}"), \"sha256\": $(json_nullable "$(get_file_sha256 "${candidate}")"), \"package_path\": $(json_string "metadata/sunshine-delivery/${label}-desklink-sunshine.json")}")
			record_status "sunshine-delivery-marker:${label}" "collected" "${candidate}" ""
		else
			record_status "sunshine-delivery-marker:${label}" "unreadable" "${candidate}" "$(explain_unreadable)"
		fi

		break
	done

	if [ "${is_found}" -eq 0 ]; then
		record_status "sunshine-delivery-marker:${label}" "missing" "${app_path}" "没有 desklink-sunshine.json，旧版本 Sunshine 不带该标记"
	fi
}

# 获取应用包路径：优先安装记录的 appBundlePath，其次 /Applications/DeskLink.app
resolve_app_bundle() {
	local recorded_path=""

	if [ -r "${INSTALL_RECORD_FILE}" ]; then
		recorded_path=$(sed -n 's/.*"appBundlePath"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "${INSTALL_RECORD_FILE}" | head -n 1)
	fi

	if [ -n "${recorded_path}" ] && [ -d "${EVIDENCE_ROOT}${recorded_path}" ]; then
		printf '%s' "${EVIDENCE_ROOT}${recorded_path}"
		return 0
	fi

	if [ -d "${DEFAULT_APP_BUNDLE}" ]; then
		printf '%s' "${DEFAULT_APP_BUNDLE}"
	fi
}

# 采集进程快照：PID、父进程、用户、启动时间与可执行路径
collect_processes() {
	local process_lines
	local pid
	local ppid
	local process_user
	local start_text
	local command_path
	local executable_path

	process_lines=$(ps -axww -o pid=,ppid=,user=,lstart=,comm= 2>/dev/null | awk '
		{
			command_path = $9

			for (field = 10; field <= NF; field++) {
				command_path = command_path " " $field
			}

			part_count = split(command_path, path_parts, "/")

			if (path_parts[part_count] ~ /^(desklink|desk-link|com\.desklink\.core|[Ss]unshine|Moonlight)$/) {
				printf "%s\t%s\t%s\t%s %s %s %s %s\t%s\n", $1, $2, $3, $4, $5, $6, $7, $8, command_path
			}
		}
	')

	if [ -z "${process_lines}" ]; then
		record_status "processes" "missing" "" "没有找到 DeskLink、Sunshine 或 Moonlight 进程"
		return 0
	fi

	while IFS=$'\t' read -r pid ppid process_user start_text command_path; do
		executable_path=""

		if command -v lsof >/dev/null 2>&1; then
			executable_path=$(lsof -a -p "${pid}" -d txt -Fn 2>/dev/null | sed -n 's/^n//p' | head -n 1)
		fi

		PROCESS_ENTRIES+=("{\"pid\": $(json_number "${pid}"), \"ppid\": $(json_number "${ppid}"), \"user\": $(json_string "${process_user}"), \"started_at\": $(json_string "${start_text}"), \"command\": $(json_string "${command_path}"), \"executable_path\": $(json_nullable "${executable_path}")}")
	done <<<"${process_lines}"

	record_status "processes" "collected" "" "ps 的 comm 列对非 ASCII 路径做转义，executable_path 取自 lsof，读不到其他用户进程时为空"
}

# 采集 launchd 服务状态，只保留 state、pid、program 与退出码行
collect_service_state() {
	local domain="$1"
	local label="$2"
	local output

	if ! command -v launchctl >/dev/null 2>&1; then
		record_status "service:${domain}/${label}" "skipped" "" "没有 launchctl"
		return 0
	fi

	output=$(launchctl print "${domain}/${label}" 2>&1)

	if [ $? -ne 0 ]; then
		SERVICE_ENTRIES+=("{\"service\": $(json_string "${domain}/${label}"), \"is_loaded\": false, \"detail\": $(json_string "$(printf '%s' "${output}" | head -n 3)")}")
		record_status "service:${domain}/${label}" "missing" "" "launchctl print 未找到该服务"
		return 0
	fi

	output=$(printf '%s\n' "${output}" | grep -E '^[[:space:]]*(state|pid|program|last exit code|runs) =' | sed 's/^[[:space:]]*//')
	SERVICE_ENTRIES+=("{\"service\": $(json_string "${domain}/${label}"), \"is_loaded\": true, \"detail\": $(json_string "${output}")}")
	record_status "service:${domain}/${label}" "collected" "" ""
}

# 从日志中获取最后一次出现的匹配行，多个文件都有时取修改时间最新的文件，参数为匹配文字与文件列表
find_last_log_line() {
	local pattern="$1"
	shift
	local file_path
	local found_line=""
	local found_mtime=-1
	local candidate_line
	local candidate_mtime

	for file_path in "$@"; do

		if [ ! -f "${file_path}" ]; then
			continue
		fi

		candidate_line=$(grep -F "${pattern}" "${file_path}" 2>/dev/null | tail -n 1)
		candidate_mtime=$(get_file_mtime "${file_path}")

		if [ -n "${candidate_line}" ] && [ "${candidate_mtime:-0}" -gt "${found_mtime}" ]; then
			found_line="${candidate_line}"
			found_mtime="${candidate_mtime:-0}"
		fi
	done

	printf '%s' "${found_line}"
}

# 采集版本与运行实例
collect_versions() {
	local app_bundle
	local helper_version=""
	local deployed_sunshine_binary=""
	local bundled_sunshine_app=""
	local bundled_moonlight_app=""
	local sunshine_version_line
	local moonlight_version_line

	app_bundle=$(resolve_app_bundle)

	if [ -z "${app_bundle}" ]; then
		record_status "app-bundle" "missing" "${DEFAULT_APP_BUNDLE}" "安装记录与 /Applications 下都没有 DeskLink.app"
	else
		record_status "app-bundle" "collected" "${app_bundle}" ""
		record_binary "desklink" "$(resolve_bundle_executable "${app_bundle}")" "${app_bundle}" "" 1
		record_binary "desk-link-bundled" "${app_bundle}/Contents/Resources/desk-link" "${app_bundle}" "" 1
		bundled_sunshine_app="${app_bundle}/Contents/Resources/Sunshine.app"
		bundled_moonlight_app="${app_bundle}/Contents/Resources/Moonlight.app"
	fi

	# desk-link version 子命令只打印 packages/core/version 的版本号，来源 apps/host-service/cmd/desk-link/main.go
	if [ -x "${HELPER_BINARY}" ] && [ -z "${EVIDENCE_ROOT}" ]; then
		helper_version=$("${HELPER_BINARY}" version 2>/dev/null | head -n 1)
	fi

	record_binary "desk-link-helper" "${HELPER_BINARY}" "" "${helper_version}" 1

	if [ -d "${DEPLOYED_SUNSHINE_APP}" ]; then
		deployed_sunshine_binary=$(resolve_bundle_executable "${DEPLOYED_SUNSHINE_APP}")
		record_binary "sunshine-deployed" "${deployed_sunshine_binary}" "${DEPLOYED_SUNSHINE_APP}" ""
		collect_delivery_marker "deployed" "${DEPLOYED_SUNSHINE_APP}"
	else
		record_status "binary:sunshine-deployed" "missing" "${DEPLOYED_SUNSHINE_APP}" "Sunshine 未部署到服务数据目录"
	fi

	if [ -n "${bundled_sunshine_app}" ] && [ -d "${bundled_sunshine_app}" ]; then
		record_binary "sunshine-bundled" "$(resolve_bundle_executable "${bundled_sunshine_app}")" "${bundled_sunshine_app}" ""
		collect_delivery_marker "bundled" "${bundled_sunshine_app}"
	fi

	if [ -n "${bundled_moonlight_app}" ] && [ -d "${bundled_moonlight_app}" ]; then
		record_binary "moonlight-bundled" "$(resolve_bundle_executable "${bundled_moonlight_app}")" "${bundled_moonlight_app}" ""
	else
		record_status "binary:moonlight-bundled" "missing" "${bundled_moonlight_app}" "应用包内没有 Moonlight.app"
	fi

	sunshine_version_line=$(find_last_log_line "Sunshine version:" "${REDACTED_DIR}"/sunshine*/sunshine.log*)
	moonlight_version_line=$(find_last_log_line "Current Moonlight version:" "${REDACTED_DIR}"/moonlight/*.log)
	DESKTOP_BUILD_LINE=$(find_last_log_line "Build Info:" "${REDACTED_DIR}"/desktop/desklink.log*)
	SUNSHINE_LOG_VERSION="${sunshine_version_line}"
	MOONLIGHT_LOG_VERSION="${moonlight_version_line}"

	collect_processes
	collect_service_state "system" "${CORE_LABEL}"
	collect_service_state "gui/${USER_UID}" "${SUNSHINE_LABEL}"
	collect_service_state "system" "${SUNSHINE_LABEL}"
}

# 读取 Sunshine 基准端口：优先 sunshine.conf 的 port，读不到时探测候选端口
resolve_sunshine_port() {
	local configured_port=""
	local candidate_index
	local candidate_port

	if [ -r "${SUNSHINE_CONFIG_FILE}" ]; then
		configured_port=$(sed -n 's/^[[:space:]]*port[[:space:]]*=[[:space:]]*\([0-9][0-9]*\).*/\1/p' "${SUNSHINE_CONFIG_FILE}" | head -n 1)

		if [ -n "${configured_port}" ]; then
			SUNSHINE_PORT="${configured_port}"
			SUNSHINE_PORT_SOURCE="${SUNSHINE_CONFIG_FILE} port"
			return 0
		fi
	else
		record_status "sunshine-config" "unreadable" "${SUNSHINE_CONFIG_FILE}" "$(explain_unreadable)；改为探测候选端口"
	fi

	if ! command -v curl >/dev/null 2>&1; then
		return 0
	fi

	candidate_index=0

	while [ "${candidate_index}" -lt "${CANDIDATE_COUNT}" ]; do
		candidate_port=$((FIRST_CANDIDATE_BASE + candidate_index * CANDIDATE_STEP))

		if curl -s --max-time 1 "http://127.0.0.1:${candidate_port}/serverinfo" 2>/dev/null | grep -q '<uniqueid>'; then
			SUNSHINE_PORT="${candidate_port}"
			SUNSHINE_PORT_SOURCE="探测候选端口(packages/core/ports 候选基准)"
			return 0
		fi

		candidate_index=$((candidate_index + 1))
	done
}

# 获取时段内日志出现的会话、配对、设备与 Moonlight 客户端标识，供两端证据包互相对照
collect_correlation_ids() {
	local id_lines
	local id_line

	id_lines=$(grep -h -o -E '(session_id|sessionID|pairing_id|device_id|deviceId|uniqueid)=[A-Za-z0-9-]+' -r "${PACKAGE_DIR}/${WINDOW_DIR_NAME}" 2>/dev/null | LC_ALL=C sort -u)

	while IFS= read -r id_line; do

		if [ -z "${id_line}" ]; then
			continue
		fi

		CORRELATION_IDS+=("$(json_string "${id_line}")")
	done <<<"${id_lines}"
}

# 采集标识：tailnet 节点名、Moonlight 客户端 uniqueid、Moonlight 保存的对端主机、本机 Sunshine 主机 UUID
collect_identifiers() {
	local settings_path=""
	local candidate
	local ini_lines
	local entry_kind
	local entry_index
	local entry_value
	local host_index
	local host_uuid
	local host_name
	local serverinfo_body

	# tailnet 节点名来源 packages/core/tailnet/tailnet.go 的启动日志，转发地址已按 IP 规则脱敏
	TAILNET_HOST_LINE=$(find_last_log_line "tailnet 节点已启动" "${REDACTED_DIR}"/service/desk-link.log*)
	TAILNET_FORWARD_LINE=$(find_last_log_line "被控端端口转发已启动" "${REDACTED_DIR}"/service/desk-link.log*)
	collect_correlation_ids

	for candidate in "${MOONLIGHT_CONFIG_DIR}/moonlight-stream.com/Moonlight.ini" "${MOONLIGHT_CONFIG_DIR}/Moonlight Game Streaming Project/Moonlight.ini"; do

		if [ -f "${candidate}" ]; then
			settings_path="${candidate}"
			break
		fi
	done

	if [ -z "${settings_path}" ]; then
		record_status "moonlight-settings" "missing" "${MOONLIGHT_CONFIG_DIR}" "没有 Moonlight.ini"
	elif [ ! -r "${settings_path}" ]; then
		record_status "moonlight-settings" "unreadable" "${settings_path}" "$(explain_unreadable)"
	else
		# 只读出 [General] uniqueid 与 [hosts] 的 uuid、hostname，不复制 Moonlight.ini
		ini_lines=$(awk '
			{ sub(/\r$/, "") }
			/^\[/ { section = $0; next }
			section == "[General]" && /^uniqueid=/ { printf "client\t-\t%s\n", substr($0, 10) }
			section == "[hosts]" && /^[0-9]+\\uuid=/ { split($0, parts, "\\"); printf "uuid\t%s\t%s\n", parts[1], substr($0, index($0, "=") + 1) }
			section == "[hosts]" && /^[0-9]+\\hostname=/ { split($0, parts, "\\"); printf "hostname\t%s\t%s\n", parts[1], substr($0, index($0, "=") + 1) }
		' "${settings_path}")

		while IFS=$'\t' read -r entry_kind entry_index entry_value; do

			case "${entry_kind}" in
				client)
					MOONLIGHT_CLIENT_UNIQUEID="${entry_value}"
					;;
				uuid)
					HOST_UUIDS+=("${entry_index}=${entry_value}")
					;;
				hostname)
					HOST_NAMES+=("${entry_index}=${entry_value}")
					;;
			esac
		done <<<"${ini_lines}"

		MOONLIGHT_SETTINGS_PATH="${settings_path}"
		record_status "moonlight-settings" "collected" "${settings_path}" "只读取 [General] uniqueid 与 [hosts] 的 uuid、hostname"
	fi

	for candidate in ${HOST_UUIDS[@]+"${HOST_UUIDS[@]}"}; do
		host_index="${candidate%%=*}"
		host_uuid="${candidate#*=}"
		host_name=""

		for entry_value in ${HOST_NAMES[@]+"${HOST_NAMES[@]}"}; do

			if [ "${entry_value%%=*}" = "${host_index}" ]; then
				host_name="${entry_value#*=}"
			fi
		done

		HOST_ENTRIES+=("{\"index\": $(json_number "${host_index}"), \"uuid\": $(json_string "${host_uuid}"), \"hostname\": $(json_nullable "${host_name}")}")
	done

	resolve_sunshine_port

	if [ -z "${SUNSHINE_PORT}" ]; then
		record_status "sunshine-serverinfo" "missing" "" "取不到 Sunshine 端口或 Sunshine 没有运行"
		return 0
	fi

	if ! command -v curl >/dev/null 2>&1; then
		record_status "sunshine-serverinfo" "skipped" "" "没有 curl"
		return 0
	fi

	serverinfo_body=$(curl -s --max-time "${SERVERINFO_TIMEOUT_SECONDS}" "http://127.0.0.1:${SUNSHINE_PORT}/serverinfo" 2>/dev/null)
	SUNSHINE_HOST_UUID=$(printf '%s' "${serverinfo_body}" | sed -n 's/.*<uniqueid>\([^<]*\)<\/uniqueid>.*/\1/p' | head -n 1)
	SUNSHINE_PROTOCOL_VERSION=$(printf '%s' "${serverinfo_body}" | sed -n 's/.*<appversion>\([^<]*\)<\/appversion>.*/\1/p' | head -n 1)

	if [ -z "${SUNSHINE_HOST_UUID}" ]; then
		record_status "sunshine-serverinfo" "failed" "http://127.0.0.1:${SUNSHINE_PORT}/serverinfo" "响应中没有 uniqueid，Sunshine 可能没有运行"
	else
		record_status "sunshine-serverinfo" "collected" "http://127.0.0.1:${SUNSHINE_PORT}/serverinfo" "只记录 uniqueid 与 appversion"
	fi
}

# 采集端口监听与连接快照：lsof 按进程名过滤，netstat 按 DeskLink 与 Sunshine 端口过滤，地址按日志规则脱敏
collect_network_snapshot() {
	local port_list=""
	local base
	local port_pattern

	mkdir -p "${PACKAGE_DIR}/network"

	if command -v lsof >/dev/null 2>&1; then
		lsof -nP -i 2>/dev/null | awk 'NR == 1 || tolower($1) ~ /desk|com\.deskl|sunshine|moonlight/' >"${WORK_DIR}/lsof-raw.txt"
		redact_log_file "${WORK_DIR}/lsof-raw.txt" "${PACKAGE_DIR}/network/lsof-processes.txt" >/dev/null
		record_status "network:lsof" "collected" "" "$(if [ "$(id -u)" -ne 0 ]; then printf '非 root 运行时看不到 root 进程 com.desklink.core 的套接字'; fi)"
	else
		record_status "network:lsof" "skipped" "" "没有 lsof"
	fi

	for base in "${SUNSHINE_PORT}" "${STANDARD_BASE}"; do

		if [ -z "${base}" ]; then
			continue
		fi

		port_list="${port_list} $((base - 5)) ${base} $((base + 1)) $((base + 21)) $((base + 9)) $((base + 10)) $((base + 11))"
	done

	port_list="${port_list} ${TAILNET_API_PORT}"
	port_pattern=$(printf '%s\n' ${port_list} | sort -u | awk '{ printf "%s[.:]%s([[:space:]]|$)", (NR > 1 ? "|" : ""), $1 }')

	if command -v netstat >/dev/null 2>&1; then
		netstat -an 2>/dev/null | awk -v pattern="${port_pattern}" 'NR <= 2 || $0 ~ pattern' >"${WORK_DIR}/netstat-raw.txt"
		redact_log_file "${WORK_DIR}/netstat-raw.txt" "${PACKAGE_DIR}/network/netstat-ports.txt" >/dev/null
		record_status "network:netstat" "collected" "" "按端口过滤：$(printf '%s' "${port_list}" | sed 's/^ //')"
	else
		record_status "network:netstat" "skipped" "" "没有 netstat"
	fi

	record_status "tailnet-status" "skipped" "" "DeskLink 内嵌 tsnet，没有本地命令可查询 tailnet 状态；需要时在界面导出诊断包"
}

# 截取时段日志中的串流参数行写入 metadata/stream-lines.txt，每行前缀为包内文件与行号
collect_stream_lines() {
	local output_path="${PACKAGE_DIR}/metadata/stream-lines.txt"

	mkdir -p "${PACKAGE_DIR}/metadata"
	(cd "${PACKAGE_DIR}" && grep -r -n -E "${STREAM_LINE_PATTERN}" "${WINDOW_DIR_NAME}" 2>/dev/null | LC_ALL=C sort -t: -k1,1 -k2,2n) >"${output_path}"
	record_status "stream-lines" "collected" "" "$(awk 'END { print NR }' "${output_path}") 行"
}

# 读取连接记录 connection-records.json 并脱敏写入包内，来源 apps/host-service/internal/records 的 FileName
collect_connection_records() {
	local records_path="${SERVICE_DATA_DIR}/connection-records.json"

	if [ ! -e "${records_path}" ]; then
		record_status "connection-records" "missing" "${records_path}" "文件不存在"
		return 0
	fi

	if [ ! -r "${records_path}" ]; then
		record_status "connection-records" "unreadable" "${records_path}" "$(explain_unreadable)"
		return 0
	fi

	redact_log_file "${records_path}" "${PACKAGE_DIR}/metadata/connection-records.json" >/dev/null
	record_status "connection-records" "collected" "${records_path}" "started_at_unix_ms 为毫秒时间戳，direction 1 为本机控制、2 为本机被控，link 1 直连、2 中继、3 局域网，result 1 只表示连接申请成功"
}

# 采集显示器、网络接口与时钟偏差概况，输出前按日志规则脱敏且不含 MAC 地址与显示器序列号
collect_system_overview() {
	local system_dir="${PACKAGE_DIR}/system"
	local raw_path="${WORK_DIR}/system-raw.txt"

	mkdir -p "${system_dir}"

	{
		printf 'macOS %s (%s)\n' "$(sw_vers -productVersion 2>/dev/null)" "$(sw_vers -buildVersion 2>/dev/null)"
		printf 'kernel %s %s\n' "$(uname -r 2>/dev/null)" "$(uname -m 2>/dev/null)"
	} >"${system_dir}/os.txt"
	record_status "system:os" "collected" "" ""

	if command -v system_profiler >/dev/null 2>&1; then
		system_profiler SPDisplaysDataType 2>/dev/null | grep -v -i -E 'serial|EDID' >"${system_dir}/displays.txt"
		record_status "system:displays" "collected" "" "system_profiler SPDisplaysDataType，已删除序列号行"
	else
		record_status "system:displays" "skipped" "" "没有 system_profiler"
	fi

	if command -v ifconfig >/dev/null 2>&1; then
		ifconfig -a 2>/dev/null | awk '/^[^ \t]/ || /^[ \t]+(inet|inet6|status|media):/' >"${raw_path}"
		redact_log_file "${raw_path}" "${system_dir}/network-interfaces.txt" >/dev/null
		record_status "system:network-interfaces" "collected" "" "ifconfig -a 只保留接口行、地址、状态与链路速率，不含 MAC，地址已脱敏"
	else
		record_status "system:network-interfaces" "skipped" "" "没有 ifconfig"
	fi

	{
		printf 'local %s\n' "$(date '+%Y-%m-%d %H:%M:%S %z')"
		printf 'utc %s\n' "$(date -u '+%Y-%m-%d %H:%M:%S')"
	} >"${system_dir}/clock.txt"

	if [ "${DESKLINK_EVIDENCE_SKIP_CLOCK_PROBE:-0}" = "1" ]; then
		record_status "system:clock-offset" "skipped" "" "DESKLINK_EVIDENCE_SKIP_CLOCK_PROBE=1"
	elif command -v sntp >/dev/null 2>&1 && sntp -t "${CLOCK_PROBE_TIMEOUT_SECONDS}" "${CLOCK_REFERENCE_SERVER}" >"${WORK_DIR}/sntp-raw.txt" 2>/dev/null; then
		printf 'sntp %s %s\n' "${CLOCK_REFERENCE_SERVER}" "$(grep -E '^[+-][0-9]' "${WORK_DIR}/sntp-raw.txt" | head -n 1 | awk '{ print $1, $2, $3 }')" >>"${system_dir}/clock.txt"
		record_status "system:clock-offset" "collected" "${CLOCK_REFERENCE_SERVER}" "clock.txt 的 sntp 行第一列为本机相对时间服务器的偏差秒数"
	else
		record_status "system:clock-offset" "failed" "${CLOCK_REFERENCE_SERVER}" "sntp 不可用或网络不通，两端日志对齐时按 README 的方法换算"
	fi
}

# 写出 metadata 目录下的 JSON 文件
write_metadata() {
	local metadata_dir="${PACKAGE_DIR}/metadata"

	mkdir -p "${metadata_dir}"

	json_array ${SOURCE_ENTRIES[@]+"${SOURCE_ENTRIES[@]}"} >"${metadata_dir}/source-files.json"

	{
		printf '{\n'
		printf '"window_start": %s,\n' "$(json_string "${WINDOW_START_TEXT}")"
		printf '"window_end": %s,\n' "$(json_string "${WINDOW_END_TEXT}")"
		printf '"utc_offset": %s,\n' "$(json_string "$(date '+%z')")"
		printf '"rule": %s,\n' "$(json_string "按行首时间戳判断，没有时间戳的续行归入前一条；Moonlight 行首是进程启动后的相对时间，按文件名时间戳加相对时间换算")"
		printf '"files": %s\n' "$(json_array ${WINDOW_ENTRIES[@]+"${WINDOW_ENTRIES[@]}"})"
		printf '}\n'
	} >"${metadata_dir}/window-summary.json"

	{
		printf '{\n'
		printf '"redacted_parameters": %s,\n' "$(json_string "${SENSITIVE_PARAM_NAMES}")"
		printf '"placeholder": %s,\n' "$(json_string "${REDACTED_VALUE}")"
		printf '"pem_placeholder": %s,\n' "$(json_string "${REDACTED_PEM}")"
		printf '"key_placeholder": %s,\n' "$(json_string "${REDACTED_KEY}")"
		printf '"rule": %s,\n' "$(json_string "逐行替换不删行；按 packages/core/redact 规则脱敏 tskey 与 nodekey 等密钥串、邮箱、非回环 IP 末段、code/password/pin/token/credential/secret 字段值；另外替换 Moonlight 配对参数(name=value、name -- value、<name>value、--pin value)与全部 PEM 块")"
		printf '"files": %s\n' "$(json_array ${REDACTION_ENTRIES[@]+"${REDACTION_ENTRIES[@]}"})"
		printf '}\n'
	} >"${metadata_dir}/redaction.json"

	{
		printf '{\n'
		printf '"desklink_app_bundle": %s,\n' "$(json_nullable "$(resolve_app_bundle)")"
		printf '"desktop_build_info_line": %s,\n' "$(json_nullable "${DESKTOP_BUILD_LINE}")"
		printf '"binaries": %s,\n' "$(json_array ${BINARY_ENTRIES[@]+"${BINARY_ENTRIES[@]}"})"
		printf '"sunshine_delivery_markers": %s,\n' "$(json_array ${MARKER_ENTRIES[@]+"${MARKER_ENTRIES[@]}"})"
		printf '"sunshine_log_version_line": %s,\n' "$(json_nullable "${SUNSHINE_LOG_VERSION}")"
		printf '"sunshine_protocol_appversion": %s,\n' "$(json_nullable "${SUNSHINE_PROTOCOL_VERSION}")"
		printf '"sunshine_protocol_appversion_note": %s,\n' "$(json_string "serverinfo 的 appversion 是 GameStream 协议版本，不是 Sunshine 发行版本，发行版本看 sunshine_log_version_line")"
		printf '"moonlight_log_version_line": %s,\n' "$(json_nullable "${MOONLIGHT_LOG_VERSION}")"
		printf '"processes": %s,\n' "$(json_array ${PROCESS_ENTRIES[@]+"${PROCESS_ENTRIES[@]}"})"
		printf '"services": %s\n' "$(json_array ${SERVICE_ENTRIES[@]+"${SERVICE_ENTRIES[@]}"})"
		printf '}\n'
	} >"${metadata_dir}/versions-and-runtime.json"

	{
		printf '{\n'
		printf '"tailnet_node_line": %s,\n' "$(json_nullable "${TAILNET_HOST_LINE}")"
		printf '"tailnet_forward_line": %s,\n' "$(json_nullable "${TAILNET_FORWARD_LINE}")"
		printf '"window_correlation_ids": %s,\n' "$(json_array ${CORRELATION_IDS[@]+"${CORRELATION_IDS[@]}"})"
		printf '"moonlight_client_uniqueid": %s,\n' "$(json_nullable "${MOONLIGHT_CLIENT_UNIQUEID}")"
		printf '"moonlight_client_uniqueid_source": %s,\n' "$(json_nullable "$(if [ -n "${MOONLIGHT_SETTINGS_PATH}" ]; then printf '%s [General] uniqueid' "${MOONLIGHT_SETTINGS_PATH}"; fi)")"
		printf '"moonlight_saved_hosts": %s,\n' "$(json_array ${HOST_ENTRIES[@]+"${HOST_ENTRIES[@]}"})"
		printf '"moonlight_saved_hosts_note": %s,\n' "$(json_string "这是本机 Moonlight 保存的对端主机标识，不是本机 Sunshine 主机 UUID")"
		printf '"sunshine_host_uuid": %s,\n' "$(json_nullable "${SUNSHINE_HOST_UUID}")"
		printf '"sunshine_host_uuid_source": %s,\n' "$(json_nullable "$(if [ -n "${SUNSHINE_PORT}" ]; then printf 'http://127.0.0.1:%s/serverinfo uniqueid' "${SUNSHINE_PORT}"; fi)")"
		printf '"sunshine_http_port": %s,\n' "$(json_number "${SUNSHINE_PORT}")"
		printf '"sunshine_http_port_source": %s\n' "$(json_nullable "${SUNSHINE_PORT_SOURCE}")"
		printf '}\n'
	} >"${metadata_dir}/identifiers.json"

	{
		printf '{\n'
		printf '"collected_at": %s,\n' "$(json_string "$(date '+%Y-%m-%dT%H:%M:%S%z')")"
		printf '"platform": "macOS",\n'
		printf '"system_version": %s,\n' "$(json_nullable "$(sw_vers -productVersion 2>/dev/null)")"
		printf '"hostname": %s,\n' "$(json_string "${HOST_LABEL}")"
		printf '"user": %s,\n' "$(json_string "${USER_NAME}")"
		printf '"is_root": %s,\n' "$(if [ "$(id -u)" -eq 0 ]; then printf 'true'; else printf 'false'; fi)"
		printf '"elevation_hint": %s,\n' "$(json_string "脚本不需要管理员权限；读不到的项状态为 unreadable 并已跳过")"
		printf '"window_start": %s,\n' "$(json_string "${WINDOW_START_TEXT}")"
		printf '"window_end": %s,\n' "$(json_string "${WINDOW_END_TEXT}")"
		printf '"items": %s\n' "$(json_array ${STATUS_ENTRIES[@]+"${STATUS_ENTRIES[@]}"})"
		printf '}\n'
	} >"${metadata_dir}/collection-status.json"
}

# 写出中文 README.txt，说明包内容与如何对照另一端
write_readme() {
	cat >"${PACKAGE_DIR}/README.txt" <<README
DeskLink macOS 实机证据包
主机：${HOST_LABEL}
目标时段：${WINDOW_START_TEXT} 至 ${WINDOW_END_TEXT}（本机时区 UTC$(date '+%z')）
采集时间：$(date '+%Y-%m-%d %H:%M:%S')，采集用户：${USER_NAME}，root：$(if [ "$(id -u)" -eq 0 ]; then printf '是'; else printf '否'; fi)

标识速查
本机 Moonlight 客户端 uniqueid：${MOONLIGHT_CLIENT_UNIQUEID:-未取得}
本机 Sunshine 主机 UUID：${SUNSHINE_HOST_UUID:-未取得}
Moonlight 保存的对端主机 UUID 见 metadata/identifiers.json 的 moonlight_saved_hosts。

目录说明
1. ${WINDOW_DIR_NAME}/：各日志在目标时段内的记录(已脱敏)，按分类分目录；没有时间戳的续行归入前一条，空文件表示时段内没有记录。包内不含时段外的日志。
2. network/：DeskLink、Sunshine、Moonlight 的端口监听与连接快照，地址已脱敏。
3. system/：系统版本、显示器(已删除序列号)、网络接口(不含 MAC，地址已脱敏)与时钟偏差。
4. metadata/：
   collection-status.json  每一项的采集结果，缺失、读不到或跳过的项写明原因
   source-files.json       原始日志路径、大小、修改时间与原文件 SHA-256
   window-summary.json     每个日志在时段内的记录数、行数、首末条时间
   redaction.json          每个文件的替换次数与行数核对
   versions-and-runtime.json  程序路径、版本、提交号、tailscale.com 版本、SHA-256、进程与 launchd 服务状态
   stream-lines.txt        时段内 Sunshine 与 Moonlight 的串流参数行，带包内文件与行号
   connection-records.json 连接记录(已脱敏)，非 root 读不到时在 collection-status.json 写明
   identifiers.json        tailnet 节点与转发启动行、时段内的会话与配对标识、Moonlight 客户端 uniqueid、保存的对端主机、本机 Sunshine 主机 UUID
   buildinfo/              Go 程序内嵌的版本、提交号与 tailscale.com 版本
   sunshine-delivery/      Sunshine 交付标记 desklink-sunshine.json 原样副本(存在时)
5. SHA256SUMS.txt：包内各文件的 SHA-256。

脱敏说明
按 packages/core/redact 规则：tskey 与 nodekey 等密钥串替换为 ${REDACTED_KEY}，邮箱只留首字符与域名，非回环 IP 末段替换为 x，code、password、pin、token、credential、secret 字段值替换为 ${REDACTED_VALUE}。
另外替换 Moonlight 配对与串流参数(${SENSITIVE_PARAM_NAMES})的值为 ${REDACTED_VALUE}，PEM 块每行替换为 ${REDACTED_PEM}；保留参数名、uniqueid、请求 uuid、phrase、devicename、设备名与端口。
未采集 Moonlight.ini 全文、私钥、证书正文、令牌与 PIN；原始未脱敏日志不在包内。

如何对照另一端
1. 本机 Moonlight 客户端 uniqueid 应出现在对端 Sunshine 日志的配对请求与已配对客户端中。
2. 对端 Moonlight 保存的主机 UUID 应等于本机 Sunshine 主机 UUID；不相等说明对端连到了旧主机或本机 Sunshine 标识已变化。
3. 两端用同一目标时段采集，按本地时间对齐；两端时区不同时按 utc_offset 换算，两端时钟偏差见 system/clock.txt。
4. Moonlight 日志行首是进程启动后的相对时间，起点取自文件名时间戳，见 window-summary.json 的 moonlight_base_time。
5. Sunshine 发行版本看 sunshine_log_version_line，serverinfo 的 appversion 只是协议版本。
6. 时段内的 session_id、pairing_id、device_id 与 uniqueid 汇总在 identifiers.json 的 window_correlation_ids，同一会话在两端应出现相同的 session_id。
7. 串流参数行(分辨率、帧率、编码器、码率、包大小、解码器)汇总在 metadata/stream-lines.txt，每行前缀为包内文件与行号。
README
}

# 生成 SHA256SUMS.txt，覆盖包内除自身外的全部文件
write_checksums() {
	local relative_path

	(
		cd "${PACKAGE_DIR}" || exit 1

		find . -type f ! -name 'SHA256SUMS.txt' | sed 's|^\./||' | LC_ALL=C sort | while IFS= read -r relative_path; do
			printf '%s  %s\n' "$(get_file_sha256 "${relative_path}")" "${relative_path}"
		done
	) >"${WORK_DIR}/SHA256SUMS.txt"

	mv "${WORK_DIR}/SHA256SUMS.txt" "${PACKAGE_DIR}/SHA256SUMS.txt"
}

# 打包 zip：macOS 用 ditto 且不带扩展属性，其他系统用 zip
build_archive() {
	local zip_path="$1"

	rm -f "${zip_path}"

	if command -v ditto >/dev/null 2>&1; then
		ditto -c -k --norsrc --noextattr --keepParent "${PACKAGE_DIR}" "${zip_path}"
		return $?
	fi

	(cd "${WORK_DIR}" && zip -q -r -X "${zip_path}" "${PACKAGE_NAME}")
}

# 解析命令行参数
parse_arguments() {

	while [ $# -gt 0 ]; do

		case "$1" in
			--start)
				WINDOW_START_TEXT="${2:-}"
				shift 2
				;;
			--end)
				WINDOW_END_TEXT="${2:-}"
				shift 2
				;;
			--minutes)
				WINDOW_MINUTES="${2:-}"
				shift 2
				;;
			--output)
				OUTPUT_DIR="${2:-}"
				shift 2
				;;
			-h | --help)
				print_usage
				exit 0
				;;
			*)
				echo "[NG] 未知参数: $1" >&2
				print_usage >&2
				exit 2
				;;
		esac
	done
}

# 获取采集对象用户：sudo 运行时取 SUDO_USER，测试可用 DESKLINK_EVIDENCE_HOME 指定主目录
resolve_user_home() {
	USER_NAME="$(id -un)"
	USER_UID="$(id -u)"

	if [ "$(id -u)" -eq 0 ] && [ -n "${SUDO_USER:-}" ]; then
		USER_NAME="${SUDO_USER}"
		USER_UID="$(id -u "${SUDO_USER}")"
	fi

	USER_HOME="${DESKLINK_EVIDENCE_HOME:-}"

	if [ -z "${USER_HOME}" ]; then
		USER_HOME=$(eval printf '%s' "~${USER_NAME}")
	fi

	# Moonlight 配置目录为 os.UserConfigDir()/DeskLink/moonlight，macOS 的 UserConfigDir 是 ~/Library/Application Support
	MOONLIGHT_CONFIG_DIR="${USER_HOME}/Library/Application Support/DeskLink/moonlight"
}

# 获取主机名标签，只保留字母、数字、点、下划线与连字符
resolve_host_label() {
	local raw_name

	raw_name=$(scutil --get LocalHostName 2>/dev/null || hostname -s 2>/dev/null || hostname)
	printf '%s' "${raw_name}" | LC_ALL=C tr -c 'A-Za-z0-9._-' '-'
}

# 校验并换算采集时段
resolve_window() {
	local now_epoch

	now_epoch=$(date '+%s')

	if [ -z "${WINDOW_END_TEXT}" ]; then
		WINDOW_END_TEXT=$(convert_epoch_to_text "${now_epoch}" '%Y-%m-%d %H:%M:%S')
	fi

	if ! WINDOW_END_EPOCH=$(convert_text_to_epoch "${WINDOW_END_TEXT}"); then
		echo "[NG] --end 格式应为 YYYY-MM-DD HH:MM:SS: ${WINDOW_END_TEXT}" >&2
		exit 2
	fi

	if [ -n "${WINDOW_MINUTES}" ] && [ -n "${WINDOW_START_TEXT}" ]; then
		echo "[NG] --start 与 --minutes 只能给一个" >&2
		exit 2
	fi

	if [ -n "${WINDOW_MINUTES}" ] && [[ ! "${WINDOW_MINUTES}" =~ ^[1-9][0-9]*$ ]]; then
		echo "[NG] --minutes 应为正整数: ${WINDOW_MINUTES}" >&2
		exit 2
	fi

	if [ -z "${WINDOW_START_TEXT}" ]; then
		WINDOW_START_TEXT=$(convert_epoch_to_text "$((WINDOW_END_EPOCH - ${WINDOW_MINUTES:-${DEFAULT_WINDOW_MINUTES}} * 60))" '%Y-%m-%d %H:%M:%S')
	fi

	if ! WINDOW_START_EPOCH=$(convert_text_to_epoch "${WINDOW_START_TEXT}"); then
		echo "[NG] --start 格式应为 YYYY-MM-DD HH:MM:SS: ${WINDOW_START_TEXT}" >&2
		exit 2
	fi

	if [ "${WINDOW_START_EPOCH}" -ge "${WINDOW_END_EPOCH}" ]; then
		echo "[NG] 开始时间必须早于结束时间: ${WINDOW_START_TEXT} 至 ${WINDOW_END_TEXT}" >&2
		exit 2
	fi

	WINDOW_LABEL="$(convert_epoch_to_text "${WINDOW_START_EPOCH}" '%Y%m%d-%H%M%S')-$(convert_epoch_to_text "${WINDOW_END_EPOCH}" '%Y%m%d-%H%M%S')"
	WINDOW_DIR_NAME="window-${WINDOW_LABEL}"
}

# 采集入口
main() {
	WINDOW_START_TEXT=""
	WINDOW_END_TEXT=""
	WINDOW_MINUTES=""
	OUTPUT_DIR=""
	STATUS_ENTRIES=()
	SOURCE_ENTRIES=()
	WINDOW_ENTRIES=()
	REDACTION_ENTRIES=()
	BINARY_ENTRIES=()
	MARKER_ENTRIES=()
	PROCESS_ENTRIES=()
	SERVICE_ENTRIES=()
	HOST_UUIDS=()
	HOST_NAMES=()
	HOST_ENTRIES=()
	MOONLIGHT_CLIENT_UNIQUEID=""
	MOONLIGHT_SETTINGS_PATH=""
	SUNSHINE_HOST_UUID=""
	SUNSHINE_PROTOCOL_VERSION=""
	SUNSHINE_PORT=""
	SUNSHINE_PORT_SOURCE=""
	SUNSHINE_LOG_VERSION=""
	MOONLIGHT_LOG_VERSION=""
	DESKTOP_BUILD_LINE=""
	TAILNET_HOST_LINE=""
	TAILNET_FORWARD_LINE=""
	CORRELATION_IDS=()

	parse_arguments "$@"
	resolve_user_home
	resolve_window

	if [ -z "${OUTPUT_DIR}" ]; then
		OUTPUT_DIR="${USER_HOME}/Desktop"

		if [ ! -d "${OUTPUT_DIR}" ]; then
			OUTPUT_DIR="${USER_HOME}"
		fi
	fi

	if ! mkdir -p "${OUTPUT_DIR}"; then
		echo "[NG] 无法创建输出目录: ${OUTPUT_DIR}" >&2
		exit 1
	fi

	OUTPUT_DIR=$(cd "${OUTPUT_DIR}" && pwd)
	HOST_LABEL=$(resolve_host_label)
	PACKAGE_NAME="DeskLink-macOS-evidence-${HOST_LABEL}-${WINDOW_LABEL}"
	WORK_DIR=$(mktemp -d "${TMPDIR:-/tmp}/desklink-evidence.XXXXXX")
	PACKAGE_DIR="${WORK_DIR}/${PACKAGE_NAME}"
	REDACTED_DIR="${WORK_DIR}/redacted"
	mkdir -p "${PACKAGE_DIR}/${WINDOW_DIR_NAME}" "${PACKAGE_DIR}/metadata" "${REDACTED_DIR}"
	trap 'rm -rf "${WORK_DIR}"' EXIT

	echo "采集时段：${WINDOW_START_TEXT} 至 ${WINDOW_END_TEXT}"
	collect_logs
	collect_versions
	collect_identifiers
	collect_network_snapshot
	collect_system_overview
	collect_stream_lines
	collect_connection_records
	write_metadata
	write_readme
	write_checksums

	local zip_path="${OUTPUT_DIR}/${PACKAGE_NAME}.zip"

	if ! build_archive "${zip_path}"; then
		echo "[NG] 打包失败: ${zip_path}" >&2
		exit 1
	fi

	if [ "$(id -u)" -eq 0 ] && [ -n "${SUDO_USER:-}" ]; then
		chown "${SUDO_USER}" "${zip_path}" 2>/dev/null
	fi

	echo "证据包：${zip_path}"
	echo "SHA-256：$(get_file_sha256 "${zip_path}")"
}

# 被测试脚本 source 时只加载函数，不执行采集
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
	main "$@"
fi
