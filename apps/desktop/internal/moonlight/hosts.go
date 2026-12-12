// 串流前按被控端 Sunshine 的实际标识核对 Moonlight 已保存的主机
// 创建日期：2026-12-10
// 修改日期：2026-12-11

package moonlight

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// serverInfoTimeout 是读取被控端 serverinfo 的上限，转发已建立时本机回环请求通常在百毫秒内返回。
const serverInfoTimeout = 5 * time.Second

// maxServerInfoBytes 是 serverinfo 响应读取上限。
const maxServerInfoBytes = 64 * 1024

// clientUniqueID 是 Moonlight 查询 serverinfo 时使用的匿名客户端标识。
const clientUniqueID = "0123456789ABCDEF"

// hostsSectionHeader 是 Moonlight 配置中保存主机列表的小节。
const hostsSectionHeader = "[hosts]"

// settingsRelativePaths 是 portable 模式下 Moonlight 配置文件相对配置目录的位置：macOS 用组织域名，其余平台用组织名。
var settingsRelativePaths = []string{
	filepath.Join("moonlight-stream.com", "Moonlight.ini"),
	filepath.Join("Moonlight Game Streaming Project", "Moonlight.ini"),
}

// hostAddressFields 是主机条目里成对保存的地址与端口字段。
var hostAddressFields = [][2]string{
	{"manualaddress", "manualport"},
	{"localaddress", "localport"},
	{"remoteaddress", "remoteport"},
	{"ipv6address", "ipv6port"},
}

// HostState 是核对后 Moonlight 对目标地址上主机的配对情况。
type HostState struct {
	// IsPaired 表示 Moonlight 保存了当前被控端标识的配对证书，且被控端没有明确拒绝该配对。
	IsPaired bool
	// RemovedCount 是删除的旧主机条目数，这些条目地址相同但标识不同。
	RemovedCount int
}

// serverInfoResponse 是 serverinfo 响应中用到的字段。
type serverInfoResponse struct {
	UniqueID string `xml:"uniqueid"`
}

// hostEntry 是 [hosts] 小节里一个主机的全部键，keys 保留原始顺序，不含编号前缀。
type hostEntry struct {
	keys   []string
	values map[string]string
}

// ReconcileHost 读取 address 上 Sunshine 的唯一标识，删除 Moonlight 配置中同一地址但标识不同的主机，并把同标识主机的手动地址指向 address。
// Moonlight 按地址找到旧主机后只轮询旧标识，换了被控端或被控端重装后会一直等待到超时。
func (launcher *Launcher) ReconcileHost(ctx context.Context, address string) (HostState, error) {
	serverUUID, err := queryServerUUID(ctx, address)

	if err != nil {
		return HostState{}, err
	}

	host, port, err := net.SplitHostPort(address)

	if err != nil {
		return HostState{}, fmt.Errorf("解析 Moonlight 地址 %q 失败: %w", address, err)
	}

	state := HostState{}

	for _, relativePath := range settingsRelativePaths {
		settingsPath := filepath.Join(launcher.options.ConfigDir, relativePath)
		fileState, err := reconcileSettingsFile(settingsPath, serverUUID, host, port)

		if err != nil {
			return HostState{}, err
		}

		state.RemovedCount += fileState.RemovedCount

		if fileState.IsPaired {
			state.IsPaired = true
		}
	}

	if !state.IsPaired {
		return state, nil
	}

	// Moonlight 保存了证书不代表被控端仍承认，被控端撤销或禁用后 Moonlight 会报"未配对"而 DeskLink 仍认为已配对。
	err = launcher.verifyServerPairing(ctx, address, serverUUID)

	if errors.Is(err, errPairingRejected) {
		slog.Info("被控端不再承认 Moonlight 保存的配对，按未配对处理", "address", address, "error", err)
		state.IsPaired = false
	} else if err != nil {
		slog.Warn("核验被控端配对状态失败，按 Moonlight 配置判断", "address", address, "error", err)
	}

	return state, nil
}

// queryServerUUID 通过 HTTP 读取 address 上 Sunshine 的 serverinfo，返回其唯一标识。
func queryServerUUID(ctx context.Context, address string) (string, error) {
	requestCtx, cancel := context.WithTimeout(ctx, serverInfoTimeout)
	defer cancel()

	nonce := make([]byte, 16)

	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("生成 serverinfo 请求标识失败: %w", err)
	}

	url := "http://" + address + "/serverinfo?uniqueid=" + clientUniqueID + "&uuid=" + hex.EncodeToString(nonce)
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, url, nil)

	if err != nil {
		return "", fmt.Errorf("创建 serverinfo 请求失败: %w", err)
	}

	response, err := http.DefaultClient.Do(request)

	if err != nil {
		return "", fmt.Errorf("读取被控端 serverinfo 失败: %w", err)
	}

	defer func() {
		_ = response.Body.Close()
	}()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("读取被控端 serverinfo 失败: HTTP %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxServerInfoBytes))

	if err != nil {
		return "", fmt.Errorf("读取被控端 serverinfo 失败: %w", err)
	}

	var info serverInfoResponse

	if err := xml.Unmarshal(body, &info); err != nil {
		return "", fmt.Errorf("解析被控端 serverinfo 失败: %w", err)
	}

	uniqueID := strings.TrimSpace(info.UniqueID)

	if uniqueID == "" {
		return "", errors.New("被控端 serverinfo 没有唯一标识")
	}

	return uniqueID, nil
}

// reconcileSettingsFile 核对一个 Moonlight 配置文件，文件不存在时视为没有保存任何主机。
func reconcileSettingsFile(settingsPath string, serverUUID string, host string, port string) (HostState, error) {
	content, err := os.ReadFile(settingsPath)

	if errors.Is(err, fs.ErrNotExist) {
		return HostState{}, nil
	}

	if err != nil {
		return HostState{}, fmt.Errorf("读取 Moonlight 配置失败: %w", err)
	}

	lineEnding := "\n"

	if strings.Contains(string(content), "\r\n") {
		lineEnding = "\r\n"
	}

	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	sectionStart, sectionEnd := findHostsSection(lines)

	if sectionStart < 0 {
		return HostState{}, nil
	}

	entries, otherLines := parseHostEntries(lines[sectionStart+1 : sectionEnd])
	state := HostState{}
	keptEntries := make([]*hostEntry, 0, len(entries))
	isChanged := false

	for _, entry := range entries {
		isSameServer := strings.EqualFold(entry.values["uuid"], serverUUID)

		if !isSameServer && entry.hasAddress(host, port) {
			state.RemovedCount++
			isChanged = true

			continue
		}

		if isSameServer {
			if entry.isPaired() {
				state.IsPaired = true
			}

			if entry.values["manualaddress"] != host || entry.values["manualport"] != port {
				entry.set("manualaddress", host)
				entry.set("manualport", port)
				isChanged = true
			}
		}

		keptEntries = append(keptEntries, entry)
	}

	if !isChanged {
		return state, nil
	}

	sectionLines := buildHostsSection(keptEntries, otherLines)
	updatedLines := make([]string, 0, len(lines)+len(sectionLines))
	updatedLines = append(updatedLines, lines[:sectionStart+1]...)
	updatedLines = append(updatedLines, sectionLines...)
	updatedLines = append(updatedLines, lines[sectionEnd:]...)

	if err := writeFileAtomically(settingsPath, []byte(strings.Join(updatedLines, lineEnding))); err != nil {
		return HostState{}, err
	}

	return state, nil
}

// findHostsSection 返回 [hosts] 小节标题行与下一个小节标题行（或文件末尾空行）的下标，没有该小节时返回 -1。
func findHostsSection(lines []string) (int, int) {
	sectionStart := -1

	for index, line := range lines {
		trimmed := strings.TrimSpace(line)

		if sectionStart < 0 {
			if trimmed == hostsSectionHeader {
				sectionStart = index
			}

			continue
		}

		if strings.HasPrefix(trimmed, "[") || trimmed == "" {
			return sectionStart, index
		}
	}

	if sectionStart < 0 {
		return -1, -1
	}

	return sectionStart, len(lines)
}

// parseHostEntries 按编号前缀把小节内的键分到各主机，size 键丢弃，其余不带编号的行原样保留。
func parseHostEntries(sectionLines []string) ([]*hostEntry, []string) {
	entriesByIndex := map[int]*hostEntry{}
	indexes := []int{}
	otherLines := []string{}

	for _, line := range sectionLines {
		prefix, rest, isFound := strings.Cut(line, `\`)
		index, err := strconv.Atoi(prefix)

		if !isFound || err != nil {
			if !strings.HasPrefix(line, "size=") {
				otherLines = append(otherLines, line)
			}

			continue
		}

		entry, isExisting := entriesByIndex[index]

		if !isExisting {
			entry = &hostEntry{values: map[string]string{}}
			entriesByIndex[index] = entry
			indexes = append(indexes, index)
		}

		entry.keys = append(entry.keys, rest)
		key, value, _ := strings.Cut(rest, "=")
		entry.values[key] = value
	}

	sortIndexes(indexes)
	entries := make([]*hostEntry, 0, len(indexes))

	for _, index := range indexes {
		entries = append(entries, entriesByIndex[index])
	}

	return entries, otherLines
}

// sortIndexes 按数值升序排列主机编号，Qt 写入时按字符串排序，"10" 会排在 "2" 之前。
func sortIndexes(indexes []int) {
	for outer := 1; outer < len(indexes); outer++ {
		for inner := outer; inner > 0 && indexes[inner-1] > indexes[inner]; inner-- {
			indexes[inner-1], indexes[inner] = indexes[inner], indexes[inner-1]
		}
	}
}

// buildHostsSection 按保留的主机重新从 1 编号并写回 size。
func buildHostsSection(entries []*hostEntry, otherLines []string) []string {
	sectionLines := append([]string{}, otherLines...)

	for position, entry := range entries {
		for _, key := range entry.keys {
			sectionLines = append(sectionLines, strconv.Itoa(position+1)+`\`+key)
		}
	}

	return append(sectionLines, "size="+strconv.Itoa(len(entries)))
}

// hasAddress 判断主机条目保存的任一地址是否就是 host:port。
func (entry *hostEntry) hasAddress(host string, port string) bool {
	for _, field := range hostAddressFields {
		if strings.EqualFold(entry.values[field[0]], host) && entry.values[field[1]] == port {
			return true
		}
	}

	return false
}

// set 更新主机条目中的键，不存在时追加。
func (entry *hostEntry) set(key string, value string) {
	entry.values[key] = value

	for index, existing := range entry.keys {
		existingKey, _, _ := strings.Cut(existing, "=")

		if existingKey == key {
			entry.keys[index] = key + "=" + value

			return
		}
	}

	entry.keys = append(entry.keys, key+"="+value)
}

// writeFileAtomically 先写入同目录临时文件再替换，避免 Moonlight 读到写了一半的配置。
func writeFileAtomically(path string, content []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".Moonlight.ini.*")

	if err != nil {
		return fmt.Errorf("创建 Moonlight 配置临时文件失败: %w", err)
	}

	temporaryPath := temporary.Name()

	if _, err := temporary.Write(content); err != nil {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("写入 Moonlight 配置失败: %w", err)
	}

	if err := temporary.Close(); err != nil {
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("写入 Moonlight 配置失败: %w", err)
	}

	if err := os.Rename(temporaryPath, path); err != nil {
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("替换 Moonlight 配置失败: %w", err)
	}

	return nil
}

// hostsFile 是读取后的 Moonlight 配置文件，lines 不含行尾，sectionStart 为 -1 表示没有 [hosts] 小节。
type hostsFile struct {
	lines        []string
	lineEnding   string
	sectionStart int
	sectionEnd   int
	entries      []*hostEntry
	otherLines   []string
}

// readHostsFile 读取并解析 Moonlight 配置文件，文件不存在时返回 nil。
func readHostsFile(settingsPath string) (*hostsFile, error) {
	content, err := os.ReadFile(settingsPath)

	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("读取 Moonlight 配置失败: %w", err)
	}

	file := &hostsFile{lineEnding: "\n"}

	if strings.Contains(string(content), "\r\n") {
		file.lineEnding = "\r\n"
	}

	file.lines = strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	file.sectionStart, file.sectionEnd = findHostsSection(file.lines)

	if file.sectionStart >= 0 {
		file.entries, file.otherLines = parseHostEntries(file.lines[file.sectionStart+1 : file.sectionEnd])
	}

	return file, nil
}

// isPaired 校验主机条目中的被控端证书，空 PEM 模板与无法解析的证书都不表示配对成功。
func (entry *hostEntry) isPaired() bool {
	_, isValid := entry.getCertificateDigest()

	return isValid
}

// getCertificateDigest 计算主机条目中有效被控端证书 DER 的 SHA-256 摘要，证书无效时第二个返回值为 false。
func (entry *hostEntry) getCertificateDigest() (string, bool) {
	certificatePEM, isFound := decodeQtByteArray(entry.values["srvcert"])

	if !isFound {
		return "", false
	}

	block, _ := pem.Decode(certificatePEM)

	if block == nil || block.Type != "CERTIFICATE" {
		return "", false
	}

	if _, err := x509.ParseCertificate(block.Bytes); err != nil {
		return "", false
	}

	digest := sha256.Sum256(block.Bytes)

	return hex.EncodeToString(digest[:]), true
}

// certificateSnapshot 记录配对进程启动前各被控端已保存的有效证书摘要，键为小写被控端标识。
type certificateSnapshot map[string]map[string]bool

// queryCertificateSnapshot 读取各配置文件中全部被控端的有效证书摘要，只保存摘要不保存证书正文。
func (launcher *Launcher) queryCertificateSnapshot() (certificateSnapshot, error) {
	snapshot := certificateSnapshot{}

	for _, relativePath := range settingsRelativePaths {
		file, err := readHostsFile(filepath.Join(launcher.options.ConfigDir, relativePath))

		if err != nil {
			return snapshot, err
		}

		if file == nil {
			continue
		}

		for _, entry := range file.entries {
			digest, isValid := entry.getCertificateDigest()

			if !isValid {
				continue
			}

			serverKey := strings.ToLower(entry.values["uuid"])

			if snapshot[serverKey] == nil {
				snapshot[serverKey] = map[string]bool{}
			}

			snapshot[serverKey][digest] = true
		}
	}

	return snapshot, nil
}

// isServerNewlyPairedInSettings 判断指定被控端是否保存了快照中不存在的有效证书，启动前残留的旧证书不算本次配对成功。
func (launcher *Launcher) isServerNewlyPairedInSettings(serverUUID string, snapshot certificateSnapshot) (bool, error) {
	previousDigests := snapshot[strings.ToLower(serverUUID)]

	for _, relativePath := range settingsRelativePaths {
		file, err := readHostsFile(filepath.Join(launcher.options.ConfigDir, relativePath))

		if err != nil {
			return false, err
		}

		if file == nil {
			continue
		}

		for _, entry := range file.entries {
			if !strings.EqualFold(entry.values["uuid"], serverUUID) {
				continue
			}

			digest, isValid := entry.getCertificateDigest()

			if isValid && !previousDigests[digest] {
				return true, nil
			}
		}
	}

	return false, nil
}

// isServerPairedInSettings 判断各配置文件中指定标识的被控端是否已保存配对证书。
func (launcher *Launcher) isServerPairedInSettings(serverUUID string) (bool, error) {
	for _, relativePath := range settingsRelativePaths {
		file, err := readHostsFile(filepath.Join(launcher.options.ConfigDir, relativePath))

		if err != nil {
			return false, err
		}

		if file == nil {
			continue
		}

		for _, entry := range file.entries {
			if strings.EqualFold(entry.values["uuid"], serverUUID) && entry.isPaired() {
				return true, nil
			}
		}
	}

	return false, nil
}

// forgetServerInSettings 删除各配置文件中指定标识的被控端条目，返回删除的条目数。
// 被控端记录为未配对时 Moonlight 仍保留旧证书，会以"已经配对"拒绝配对且不提交 PIN，必须先删除。
func (launcher *Launcher) forgetServerInSettings(serverUUID string) (int, error) {
	removedCount := 0

	for _, relativePath := range settingsRelativePaths {
		settingsPath := filepath.Join(launcher.options.ConfigDir, relativePath)
		file, err := readHostsFile(settingsPath)

		if err != nil {
			return removedCount, err
		}

		if file == nil || file.sectionStart < 0 {
			continue
		}

		keptEntries := make([]*hostEntry, 0, len(file.entries))

		for _, entry := range file.entries {
			if strings.EqualFold(entry.values["uuid"], serverUUID) {
				removedCount++

				continue
			}

			keptEntries = append(keptEntries, entry)
		}

		if len(keptEntries) == len(file.entries) {
			continue
		}

		sectionLines := buildHostsSection(keptEntries, file.otherLines)
		updatedLines := make([]string, 0, len(file.lines)+len(sectionLines))
		updatedLines = append(updatedLines, file.lines[:file.sectionStart+1]...)
		updatedLines = append(updatedLines, sectionLines...)
		updatedLines = append(updatedLines, file.lines[file.sectionEnd:]...)

		if err := writeFileAtomically(settingsPath, []byte(strings.Join(updatedLines, file.lineEnding))); err != nil {
			return removedCount, err
		}
	}

	return removedCount, nil
}
