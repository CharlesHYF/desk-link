#!/usr/bin/env bash
# 测试 macOS 证据采集脚本的脱敏、时间窗口截取、构建信息读取与完整打包流程
# 创建日期：2026-12-11
# 修改日期：2026-12-12

set -uo pipefail

TEST_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPT_PATH="${TEST_DIR}/../collect-evidence-macos.sh"
FAILURE_COUNT=0
CASE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/desklink-evidence-test.XXXXXX")"
trap 'rm -rf "${CASE_DIR}"' EXIT

# shellcheck source=../collect-evidence-macos.sh
source "${SCRIPT_PATH}"

# 记录一条失败断言
report_failure() {
	echo "  [FAIL] $1"
	FAILURE_COUNT=$((FAILURE_COUNT + 1))
}

# 断言两个值相等
assert_equal() {

	if [ "$1" != "$2" ]; then
		report_failure "$3：期望 [$2]，实际 [$1]"
	fi
}

# 断言文件包含固定文字
assert_contains() {

	if ! grep -qF -- "$2" "$1"; then
		report_failure "$3：$1 中没有 [$2]"
	fi
}

# 断言文件不含固定文字
assert_not_contains() {

	if grep -qF -- "$2" "$1"; then
		report_failure "$3：$1 中仍有 [$2]"
	fi
}

# 写出含配对参数、Sunshine 调试行、PEM 块、PIN、密钥串、邮箱与 IP 的样例日志
write_sample_log() {
	local sample_path="$1"

	{
		printf '%s\n' '00:00:02 - Qt Info: Executing request: "http://[::1]:41989/pair?uniqueid=a2bf2351bd0a2bb0&uuid=4d3661a2a2f04a7e99655003cccf9dc8&devicename=roth&updateState=1&phrase=getservercert&salt=SALTSECRET01&clientcert=CLIENTCERTSECRET02"'
		printf '%s\n' '00:00:08 - Qt Info: Executing request: "http://[::1]:41989/pair?uniqueid=a2bf2351bd0a2bb0&uuid=957f8879&devicename=roth&updateState=1&clientchallenge=CHALLENGESECRET03"'
		printf '%s\r\n' '00:00:09 - Qt Info: Executing request: "http://[::1]:41989/pair?uniqueid=a2bf2351bd0a2bb0&uuid=61af9155&devicename=roth&updateState=1&serverchallengeresp=RESPSECRET04"'
		printf '%s\n' '00:00:10 - Qt Info: Executing request: "http://[::1]:41989/pair?uniqueid=a2bf2351bd0a2bb0&uuid=c98dec7e&devicename=roth&updateState=1&clientpairingsecret=PAIRSECRET05"'
		printf '%s\n' '[2026-12-11 15:44:16.747]: Debug: salt -- SALTSECRET06'
		printf '%s\n' '[2026-12-11 15:44:16.748]: Debug: <pairingsecret>PAIRSECRET07</pairingsecret><paired>1</paired>'
		printf '%s\n' 'time=2026-12-11T15:44:17.000+08:00 level=INFO msg=launch args="pair 127.0.0.1:41989 --pin 4821" url="/launch?rikey=RIKEYSECRET09&rikeyid=12345678"'
		printf '%s\n' '-----BEGIN CERTIFICATE-----'
		printf '%s\n' 'PEMBODYSECRET10'
		printf '%s\n' 'PEMBODYSECRET11'
		printf '%s\n' '-----END CERTIFICATE----- trailing'
		printf '%s\n' 'certificate=@ByteArray(-----BEGIN PRIVATE KEY-----\nINLINESECRET12\n-----END PRIVATE KEY-----\n)'
		printf '%s\n' 'keep xsalt=KEEPVALUE13 and salt=***'
		printf '%s\n' 'time=2026-12-11T15:44:18.000+08:00 level=INFO msg=login authkey=tskey-auth-kAbC123-SECRET14 node=nodekey:0123456789abcdef0123 user=alice@example.com'
		printf '%s\n' 'time=2026-12-11T15:44:19.000+08:00 level=INFO msg=被控端端口转发已启动 tailnetAddress=100.84.117.73 peer=fd7a:115c:a1e0::1234 listen=[::]:47980 local=127.0.0.1:41989 code=654321 {"token": "TOKENSECRET15"}'
	} >"${sample_path}"
}

# 用例：核心脱敏规则与 packages/core/redact 的测试向量一致
test_core_redact_vectors() {
	echo "[case] 核心脱敏规则对齐 packages/core/redact"
	local input_path="${CASE_DIR}/vectors.log"
	local output_path="${CASE_DIR}/vectors.redacted.log"
	local line_number=0
	local expected_line
	local actual_line
	local expected_lines=(
		'login a***@example.com ok'
		'peer 100.64.1.x:47989 up'
		'addr fd7a:115c:a1e0::x up'
		'addr fd7a:115c:a1e0::x: failed'
		'key [已移除密钥] end'
		'node [已移除密钥] end'
		'pair code=*** done'
		'PIN=*** Password=***'
		'{"password":"***","name":"x"}'
		'{"token": "***"}'
		'secret="***" tail'
		'{"temporaryCode":"***"}'
		'credential=*** secret=***'
		'device work-mac connected'
		'listen 127.0.0.1:47980'
		'listen ::1'
		'at 12:30:45 done'
		'version 999.1.1.1'
	)

	{
		printf '%s\n' 'login alice@example.com ok'
		printf '%s\n' 'peer 100.64.1.23:47989 up'
		printf '%s\n' 'addr fd7a:115c:a1e0::1234 up'
		printf '%s\n' 'addr fd7a:115c:a1e0::1234: failed'
		printf '%s\n' 'key tskey-auth-kAbC123-xyz789 end'
		printf '%s\n' 'node nodekey:0123456789abcdef0123 end'
		printf '%s\n' 'pair code=123456 done'
		printf '%s\n' 'PIN=4321 Password=abc12345'
		printf '%s\n' '{"password":"abc12345","name":"x"}'
		printf '%s\n' '{"token": "abc"}'
		printf '%s\n' 'secret="a b c" tail'
		printf '%s\n' '{"temporaryCode":"123456"}'
		printf '%s\n' 'credential=abc secret=def'
		printf '%s\n' 'device work-mac connected'
		printf '%s\n' 'listen 127.0.0.1:47980'
		printf '%s\n' 'listen ::1'
		printf '%s\n' 'at 12:30:45 done'
		printf '%s\n' 'version 999.1.1.1'
	} >"${input_path}"

	redact_log_file "${input_path}" "${output_path}" >/dev/null

	for expected_line in "${expected_lines[@]}"; do
		line_number=$((line_number + 1))
		actual_line=$(sed -n "${line_number}p" "${output_path}")
		assert_equal "${actual_line}" "${expected_line}" "第 ${line_number} 行"
	done
}

# 用例：配对参数、PEM、密钥串、邮箱与 IP 全部替换，标识与端口保留，行数不变且再次处理不再替换
test_redact_log_file() {
	echo "[case] redact_log_file"
	local sample_path="${CASE_DIR}/sample.log"
	local output_path="${CASE_DIR}/sample.redacted.log"
	local second_path="${CASE_DIR}/sample.redacted.twice.log"
	local replacement_count
	local second_count
	local secret

	write_sample_log "${sample_path}"
	replacement_count=$(redact_log_file "${sample_path}" "${output_path}")

	for secret in SALTSECRET01 CLIENTCERTSECRET02 CHALLENGESECRET03 RESPSECRET04 PAIRSECRET05 SALTSECRET06 PAIRSECRET07 4821 RIKEYSECRET09 12345678 PEMBODYSECRET10 PEMBODYSECRET11 INLINESECRET12 SECRET14 0123456789abcdef alice@ 100.84.117.73 a1e0::1234 654321 TOKENSECRET15; do
		assert_not_contains "${output_path}" "${secret}" "敏感值已替换"
	done

	for secret in 'salt=***' 'clientcert=***' 'clientchallenge=***' 'serverchallengeresp=***' 'clientpairingsecret=***' 'salt -- ***' '<pairingsecret>***</pairingsecret>' '--pin ***' 'rikey=***&rikeyid=***' 'authkey=[已移除密钥]' 'a***@example.com' 'tailnetAddress=100.84.117.x' 'peer=fd7a:115c:a1e0::x' 'code=***' '"token": "***"'; do
		assert_contains "${output_path}" "${secret}" "参数名保留"
	done

	for secret in 'uniqueid=a2bf2351bd0a2bb0' 'uuid=4d3661a2a2f04a7e99655003cccf9dc8' 'phrase=getservercert' 'devicename=roth' '<paired>1</paired>' 'xsalt=KEEPVALUE13' ' trailing' 'certificate=@ByteArray([已移除 PEM]\n)' 'http://[::1]:41989' 'listen=[::]:47980' 'local=127.0.0.1:41989' '[2026-12-11 15:44:16.747]' 'time=2026-12-11T15:44:19.000+08:00'; do
		assert_contains "${output_path}" "${secret}" "非敏感内容保留"
	done

	assert_equal "$(count_file_lines "${output_path}")" "$(count_file_lines "${sample_path}")" "行数不变"
	assert_equal "$(sed -n '3p' "${output_path}" | od -c | grep -c '\\r')" "1" "CRLF 行尾保留"
	assert_equal "$(sed -n '9p' "${output_path}")" "[已移除 PEM]" "PEM 正文逐行替换"
	assert_equal "${replacement_count}" "19" "替换次数"

	second_count=$(redact_log_file "${output_path}" "${second_path}")
	assert_equal "${second_count}" "0" "再次处理不再替换"

	if ! cmp -s "${output_path}" "${second_path}"; then
		report_failure "再次处理后内容应不变"
	fi
}

# 用例：时段截取按行首时间判断，含两端边界，续行归入前一条，Moonlight 按相对时间换算
test_slice_log_window() {
	echo "[case] slice_log_window"
	local source_path="${CASE_DIR}/window.log"
	local output_path="${CASE_DIR}/window.out.log"
	local summary
	local start_epoch
	local end_epoch

	{
		printf '%s\n' 'time=2026-12-11T15:43:39.999+08:00 level=INFO msg=before'
		printf '%s\n' 'continuation of before'
		printf '%s\n' 'time=2026-12-11T15:43:40.100+08:00 level=INFO msg=inside-first'
		printf '%s\n' 'continuation of inside'
		printf '%s\n' '[2026-12-11 15:46:40.999]: Info: inside-last'
		printf '%s\n' '[2026-12-11 15:46:41.000]: Info: after'
		printf '%s\n' 'continuation of after'
	} >"${source_path}"

	summary=$(slice_log_window "${source_path}" "${output_path}" "2026-12-11 15:43:40" "2026-12-11 15:46:40" "" "" "")
	assert_equal "${summary}" "$(printf '2\t3\t2026-12-11 15:43:40\t2026-12-11 15:46:40')" "时段摘要"
	assert_equal "$(count_file_lines "${output_path}")" "3" "时段行数"
	assert_contains "${output_path}" "continuation of inside" "续行归入前一条"
	assert_not_contains "${output_path}" "continuation of before" "时段前续行排除"
	assert_not_contains "${output_path}" "after" "时段后记录排除"

	start_epoch=$(convert_text_to_epoch "2026-12-11 15:43:40")
	end_epoch=$(convert_text_to_epoch "2026-12-11 15:46:40")
	{
		printf '%s\n' '00:00:00 - SDL Info (0): started'
		printf '%s\n' '00:00:05 - Qt Info: inside'
		printf '%s\n' '00:04:00 - Qt Info: after'
	} >"${source_path}"

	summary=$(slice_log_window "${source_path}" "${output_path}" "2026-12-11 15:43:40" "2026-12-11 15:46:40" "${start_epoch}" "${end_epoch}" "$((start_epoch - 3))")
	assert_equal "$(printf '%s' "${summary}" | cut -f 1,2)" "$(printf '1\t1')" "Moonlight 相对时间换算"
	assert_contains "${output_path}" "00:00:05 - Qt Info: inside" "Moonlight 时段内记录"
	assert_equal "$(get_moonlight_base_epoch "Moonlight-desklink-1796975090130.log")" "1796975090" "毫秒文件名"
	assert_equal "$(get_moonlight_base_epoch "Moonlight-1796975029.log")" "1796975029" "秒文件名"
}

# 用例：不依赖 go 从程序文件读取内嵌的 DeskLink 版本、提交号与 tailscale.com 版本
test_read_go_buildinfo() {
	echo "[case] read_go_buildinfo"
	local binary_path="${CASE_DIR}/fake-binary"

	{
		printf 'binary-prefix\000'
		printf 'path\tgithub.com/CharlesHYF/desk-link/apps/host-service/cmd/desk-link\n'
		printf 'dep\ttailscale.com\tv1.102.4\th1:abc=\n'
		printf 'build\t-ldflags="-X github.com/CharlesHYF/desk-link/packages/core/version.Version=0.1.0-dev.20261211.gf4d70e5"\n'
		printf 'build\tvcs.revision=f4d70e52dda5f843f23d69230a6aa3163ba7570a\n'
		printf 'build\tvcs.modified=false\n'
		printf '\000binary-suffix'
	} >"${binary_path}"

	assert_contains <(read_go_buildinfo "${binary_path}") "$(printf 'dep\ttailscale.com\tv1.102.4')" "tailscale.com 版本"
	assert_contains <(read_go_buildinfo "${binary_path}") "core/version.Version=0.1.0-dev.20261211.gf4d70e5" "DeskLink 版本"
	assert_contains <(read_go_buildinfo "${binary_path}") "$(printf 'build\tvcs.revision=f4d70e52dda5f843f23d69230a6aa3163ba7570a')" "提交号"
	assert_equal "$(read_go_buildinfo "${CASE_DIR}/missing-binary" | wc -l | tr -d ' ')" "0" "程序不存在时输出为空"
}

# 用例：--minutes 与 --start 互斥，--minutes 必须是正整数，按结束时间往前推算开始时间
test_window_arguments() {
	echo "[case] 时间窗口参数"
	local error_output

	error_output=$(bash "${SCRIPT_PATH}" --start "2026-12-11 15:43:40" --minutes 5 2>&1)
	assert_equal "$?" "2" "--start 与 --minutes 同时给出时退出码"
	assert_contains <(printf '%s\n' "${error_output}") "只能给一个" "互斥提示"

	error_output=$(bash "${SCRIPT_PATH}" --minutes 0 2>&1)
	assert_equal "$?" "2" "--minutes 0 的退出码"

	error_output=$(bash "${SCRIPT_PATH}" --end "2026/12/11" 2>&1)
	assert_equal "$?" "2" "--end 格式错误的退出码"

	WINDOW_START_TEXT=""
	WINDOW_END_TEXT="2026-12-11 15:46:40"
	WINDOW_MINUTES="3"
	resolve_window
	assert_equal "${WINDOW_START_TEXT}" "2026-12-11 15:43:40" "按分钟数推算开始时间"
	assert_equal "${WINDOW_DIR_NAME}" "window-20261211-154340-20261211-154640" "时段目录名"
	WINDOW_MINUTES=""
}

# 按 SHA256SUMS.txt 重新计算并对比，全部一致时返回 0
verify_checksums() {
	local expected_sha
	local relative_path
	local listed_count=0

	while read -r expected_sha relative_path; do
		listed_count=$((listed_count + 1))

		if [ "$(get_file_sha256 "${relative_path}")" != "${expected_sha}" ]; then
			echo "  校验不一致：${relative_path}"
			return 1
		fi
	done <SHA256SUMS.txt

	if [ "${listed_count}" -ne "$(find . -type f ! -name 'SHA256SUMS.txt' | wc -l | tr -d ' ')" ]; then
		echo "  SHA256SUMS.txt 条目数与包内文件数不一致"
		return 1
	fi
}

# 用例：在临时目录布局上完整运行，包内只有时段内记录，缺失项写入采集状态，包内不含原始敏感值
test_full_collection() {
	echo "[case] main 完整采集"

	if ! command -v unzip >/dev/null 2>&1 || { ! command -v ditto >/dev/null 2>&1 && ! command -v zip >/dev/null 2>&1; }; then
		echo "  [SKIP] 本机缺少 zip 或 unzip，跳过完整采集用例"
		return 0
	fi

	local fixture_root="${CASE_DIR}/root"
	local fixture_home="${CASE_DIR}/home"
	local output_dir="${CASE_DIR}/output"
	local extract_dir="${CASE_DIR}/extract"
	local window_name="window-20261211-154340-20261211-154640"
	local run_output
	local zip_path
	local package_dir
	local relative_path

	mkdir -p "${fixture_root}/Library/Logs/DeskLink" "${fixture_root}/Library/Application Support/DeskLink/sunshine/runtime" "${fixture_home}/Library/Logs/DeskLink" "${fixture_home}/Library/Application Support/DeskLink/moonlight/moonlight-stream.com" "${output_dir}" "${extract_dir}"
	write_sample_log "${fixture_root}/Library/Application Support/DeskLink/sunshine/runtime/sunshine.log"
	{
		printf '%s\n' '[2026-12-11 15:40:00.000]: Info: Sunshine version: 0.0.0 commit: 89be477e'
		printf '%s\n' '[2026-12-11 15:45:00.000]: Info: New streaming session started [active sessions: 1]'
		printf '%s\n' '[2026-12-11 15:45:00.100]: Info: SCCapture stream configured: 1920x1080 @ 60 fps'
		printf '%s\n' '[2026-12-11 15:47:00.000]: Info: Creating encoder [hevc_vt]'
	} >"${fixture_root}/Library/Application Support/DeskLink/sunshine/runtime/sunshine.log.1"
	{
		printf '%s\n' 'time=2026-12-11T15:30:00.000+08:00 level=INFO msg="tailnet 节点已启动" hostname=HoladeAir.lan'
		printf '%s\n' 'time=2026-12-11T15:43:00.000+08:00 level=INFO msg=outside-window session_id=OUTSIDE0000'
		printf '%s\n' 'time=2026-12-11T15:44:00.371+08:00 level=INFO msg="开始提交配对 PIN" session_id=6c3da4b99ad63d7aa4944691596fcdce pairing_id=b48b2471f2e48201787db629f40482f7'
		printf '%s\n' 'time=2026-12-11T15:44:01.000+08:00 level=INFO msg=被控端端口转发已启动 tailnetAddress=100.84.117.73'
	} >"${fixture_root}/Library/Logs/DeskLink/desk-link.log"
	printf '%s\n' '[{"record_id":"r1","peer_name":"charles-3","link":1,"result":1,"note":"from 100.84.117.73"}]' >"${fixture_root}/Library/Application Support/DeskLink/connection-records.json"
	printf '%s\n' 'time=2026-12-11T15:43:48.829+08:00 level=INFO msg="Build Info:" vcs.revision=f4d70e52dda5f843f23d69230a6aa3163ba7570a' >"${fixture_home}/Library/Logs/DeskLink/desklink.log"
	write_sample_log "${fixture_home}/Library/Application Support/DeskLink/moonlight/Moonlight-$(convert_text_to_epoch "2026-12-11 15:43:49").log"
	printf '%s\n' '00:00:20 - SDL Info (0): Video stream is 1920x1080x60 (format 0x100)' >>"${fixture_home}/Library/Application Support/DeskLink/moonlight/Moonlight-$(convert_text_to_epoch "2026-12-11 15:43:49").log"
	printf '%s\n' 'port = 65003' >"${fixture_root}/Library/Application Support/DeskLink/sunshine/sunshine.conf"
	{
		printf '%s\n' '[General]'
		printf '%s\n' 'certificate=@ByteArray(CERTSECRET20)'
		printf '%s\n' 'key=@ByteArray(KEYSECRET21)'
		printf '%s\n' 'uniqueid=a2bf2351bd0a2bb0'
		printf '%s\n' ''
		printf '%s\n' '[hosts]'
		printf '%s\n' '1\hostname=DeskLink'
		printf '%s\n' '1\srvcert=@ByteArray(SRVCERTSECRET22)'
		printf '%s\n' '1\uuid=C0F11D16-85BE-300B-C008-C5291C63974C'
		printf '%s\n' 'size=1'
	} >"${fixture_home}/Library/Application Support/DeskLink/moonlight/moonlight-stream.com/Moonlight.ini"

	run_output=$(DESKLINK_EVIDENCE_SKIP_CLOCK_PROBE=1 DESKLINK_EVIDENCE_ROOT="${fixture_root}" DESKLINK_EVIDENCE_HOME="${fixture_home}" bash "${SCRIPT_PATH}" --start "2026-12-11 15:43:40" --end "2026-12-11 15:46:40" --output "${output_dir}" 2>&1)
	zip_path=$(printf '%s\n' "${run_output}" | sed -n 's/^证据包：//p')

	if [ -z "${zip_path}" ] || [ ! -f "${zip_path}" ]; then
		report_failure "没有生成 zip：${run_output}"
		return 0
	fi

	assert_contains <(printf '%s\n' "${run_output}") "SHA-256：" "打印 zip 的 SHA-256"

	case "${zip_path##*/}" in
		DeskLink-macOS-evidence-*-20261211-154340-20261211-154640.zip) ;;
		*)
			report_failure "zip 文件名应含平台、主机名与时段：${zip_path##*/}"
			;;
	esac

	if unzip -l "${zip_path}" | grep -qE '__MACOSX|/\._'; then
		report_failure "zip 内不应带扩展属性条目"
	fi

	(cd "${extract_dir}" && unzip -q "${zip_path}")
	package_dir="${extract_dir}/$(basename "${zip_path}" .zip)"

	for relative_path in README.txt SHA256SUMS.txt metadata/collection-status.json metadata/identifiers.json metadata/redaction.json metadata/source-files.json metadata/versions-and-runtime.json metadata/window-summary.json metadata/stream-lines.txt metadata/connection-records.json system/os.txt system/clock.txt "${window_name}/service/desk-link.log" "${window_name}/desktop/desklink.log" "${window_name}/sunshine/sunshine.log" "${window_name}/sunshine/sunshine.log.1"; do

		if [ ! -f "${package_dir}/${relative_path}" ]; then
			report_failure "包内缺少 ${relative_path}"
		fi
	done

	if [ -e "${package_dir}/raw-full" ]; then
		report_failure "包内不应有完整日志副本 raw-full"
	fi

	if grep -rqE 'SALTSECRET01|PAIRSECRET05|PEMBODYSECRET10|CERTSECRET20|KEYSECRET21|SRVCERTSECRET22|4821|SECRET14|TOKENSECRET15|100\.84\.117\.73|alice@' "${package_dir}"; then
		report_failure "包内仍有原始敏感值"
	fi

	assert_not_contains "${package_dir}/${window_name}/service/desk-link.log" "OUTSIDE0000" "时段前的记录不进包"
	assert_not_contains "${package_dir}/${window_name}/sunshine/sunshine.log.1" "hevc_vt" "时段后的记录不进包"
	assert_contains "${package_dir}/${window_name}/sunshine/sunshine.log.1" "New streaming session started" "时段内的轮转日志记录进包"
	assert_contains "${package_dir}/metadata/stream-lines.txt" "${window_name}/sunshine/sunshine.log.1:2:" "串流参数行带文件与行号"
	assert_contains "${package_dir}/metadata/stream-lines.txt" "Video stream is 1920x1080x60" "Moonlight 视频格式行"
	assert_contains "${package_dir}/metadata/connection-records.json" '100.84.117.x' "连接记录已脱敏"
	assert_contains "${package_dir}/metadata/identifiers.json" '"moonlight_client_uniqueid": "a2bf2351bd0a2bb0"' "客户端 uniqueid"
	assert_contains "${package_dir}/metadata/identifiers.json" 'C0F11D16-85BE-300B-C008-C5291C63974C' "保存的对端主机 UUID"
	assert_contains "${package_dir}/metadata/identifiers.json" 'hostname=HoladeAir.lan' "tailnet 节点名"
	assert_contains "${package_dir}/metadata/identifiers.json" '"session_id=6c3da4b99ad63d7aa4944691596fcdce"' "时段内会话标识"
	assert_not_contains "${package_dir}/metadata/identifiers.json" 'OUTSIDE0000' "时段外会话标识不汇总"
	assert_contains "${package_dir}/metadata/identifiers.json" '"sunshine_http_port": 65003' "从 sunshine.conf 读取端口"
	assert_contains "${package_dir}/metadata/collection-status.json" '"item": "app-bundle", "status": "missing"' "缺少应用包时记录 missing"
	assert_contains "${package_dir}/metadata/collection-status.json" '"item": "sunshine-serverinfo", "status": "failed"' "Sunshine 没有运行时记录 failed"
	assert_contains "${package_dir}/metadata/collection-status.json" '"item": "system:clock-offset", "status": "skipped"' "跳过时钟偏差测量"
	assert_contains "${package_dir}/metadata/redaction.json" '"name": "sunshine.log", "replacements": 19' "记录替换次数"
	assert_contains "${package_dir}/metadata/versions-and-runtime.json" 'commit: 89be477e' "Sunshine 日志版本行"
	assert_contains "${package_dir}/metadata/versions-and-runtime.json" 'vcs.revision=f4d70e52dda5f843f23d69230a6aa3163ba7570a' "桌面端构建信息行"

	if ! (cd "${package_dir}" && verify_checksums); then
		report_failure "SHA256SUMS.txt 校验失败"
	fi
}

test_core_redact_vectors
test_redact_log_file
test_slice_log_window
test_read_go_buildinfo
test_window_arguments
test_full_collection

if [ "${FAILURE_COUNT}" -gt 0 ]; then
	echo "[NG] 证据采集脚本测试失败 ${FAILURE_COUNT} 项"
	exit 1
fi

echo "[OK] 证据采集脚本测试全部通过"
