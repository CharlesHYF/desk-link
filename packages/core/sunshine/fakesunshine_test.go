// 测试用 Sunshine 替身，由测试二进制自身按 Sunshine 命令行约定冒充
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package sunshine

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fakeModeEnv 非空时测试二进制作为 Sunshine 替身运行，取值见 runFakeSunshine。
const fakeModeEnv = "DESKLINK_FAKE_SUNSHINE"

// fakeRecord 是替身每次被调用时记录的启动信息。
type fakeRecord struct {
	Args []string `json:"args"`
	Home string   `json:"home"`
	XDG  string   `json:"xdg"`
	Dir  string   `json:"dir"`
}

// fakeAppsRelativePath 是替身按当前工作目录查找的默认应用清单，对应 Sunshine 的 SUNSHINE_ASSETS_DIR "/apps.json"。
var fakeAppsRelativePath = filepath.Join("assets", "apps.json")

// fakeBinaryPath 是带 assets/apps.json 的替身可执行文件副本，由 TestMain 在替身模式之外创建。
var fakeBinaryPath string

// fakeState 是替身保存的凭据。
type fakeState struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// TestMain 在替身模式或锁定端口子进程模式下直接运行对应逻辑，否则运行正常测试。
func TestMain(m *testing.M) {
	if os.Getenv(reserveBaseChildEnv) != "" {
		os.Exit(runReserveBaseChild())
	}

	mode := os.Getenv(fakeModeEnv)

	if mode != "" {
		os.Exit(runFakeSunshine(mode, os.Args[1:]))
	}

	os.Exit(runWithFakeBinary(m))
}

// runWithFakeBinary 创建替身可执行文件副本与 assets/apps.json，运行全部测试后清理副本目录。
func runWithFakeBinary(m *testing.M) int {
	fakeDir, err := os.MkdirTemp("", "desklink-fake-sunshine-")

	if err != nil {
		fmt.Fprintln(os.Stderr, "创建替身目录失败", err)

		return 1
	}

	defer func() {
		_ = os.RemoveAll(fakeDir)
	}()

	fakeBinaryPath, err = installFakeBinary(fakeDir, true)

	if err != nil {
		fmt.Fprintln(os.Stderr, "安装替身失败", err)

		return 1
	}

	return m.Run()
}

// installFakeBinary 把测试二进制复制到 dir 作为替身，withAssets 为 true 时在同目录写入 assets/apps.json。
func installFakeBinary(dir string, withAssets bool) (string, error) {
	sourcePath, err := os.Executable()

	if err != nil {
		return "", err
	}

	name := "sunshine-fake"

	if runtime.GOOS == "windows" {
		name += ".exe"
	}

	targetPath := filepath.Join(dir, name)

	if err := copyFakeFile(sourcePath, targetPath, 0o755); err != nil {
		return "", err
	}

	if !withAssets {
		return targetPath, nil
	}

	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		return "", err
	}

	if err := os.WriteFile(filepath.Join(dir, fakeAppsRelativePath), []byte("{\"apps\":[]}\n"), 0o644); err != nil {
		return "", err
	}

	return targetPath, nil
}

// copyFakeFile 复制文件内容并设置权限。
func copyFakeFile(sourcePath string, targetPath string, mode os.FileMode) error {
	source, err := os.Open(sourcePath)

	if err != nil {
		return err
	}

	defer func() {
		_ = source.Close()
	}()

	target, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)

	if err != nil {
		return err
	}

	if _, err := io.Copy(target, source); err != nil {
		_ = target.Close()

		return err
	}

	return target.Close()
}

// runFakeSunshine 按模式运行替身：ok、ignore-term、exit、silent、creds-fail、creds-silent。
func runFakeSunshine(mode string, args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(os.Stderr, "缺少配置文件参数")

		return 2
	}

	configFile := args[0]
	settings, err := readFakeConfig(configFile)

	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 2
	}

	recordFakeStart(configFile, args)

	if len(args) > 1 && args[1] == "--creds" {
		return runFakeCredentials(mode, settings, args[2:])
	}

	switch mode {
	case "exit":
		fmt.Fprintln(os.Stderr, "fatal: cannot bind port")

		return 3
	case "silent":
		time.Sleep(time.Hour)

		return 0
	case "ignore-term":
		signal.Ignore(syscall.SIGTERM)
	}

	return serveFakeSunshine(configFile, settings)
}

// readFakeConfig 解析 key = value 形式的配置文件。
func readFakeConfig(configFile string) (map[string]string, error) {
	file, err := os.Open(configFile)

	if err != nil {
		return nil, err
	}

	defer func() {
		_ = file.Close()
	}()

	settings := map[string]string{}
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		key, value, found := strings.Cut(scanner.Text(), " = ")

		if found {
			settings[key] = value
		}
	}

	return settings, scanner.Err()
}

// recordFakeStart 把本次调用的参数与环境追加到配置目录的记录文件。
func recordFakeStart(configFile string, args []string) {
	record := fakeRecord{
		Args: args,
		Home: os.Getenv("HOME"),
		XDG:  os.Getenv("XDG_CONFIG_HOME"),
	}

	if workDir, err := os.Getwd(); err == nil {
		record.Dir = workDir
	}

	content, err := json.Marshal(record)

	if err != nil {
		return
	}

	recordPath := filepath.Join(filepath.Dir(configFile), "fake-record.jsonl")
	file, err := os.OpenFile(recordPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)

	if err != nil {
		return
	}

	_, _ = file.Write(append(content, '\n'))
	_ = file.Close()
}

// runFakeCredentials 处理 --creds 命令，把用户名与密码写入 credentials_file。
func runFakeCredentials(mode string, settings map[string]string, credentialArgs []string) int {
	if len(credentialArgs) != 2 {
		fmt.Fprintln(os.Stderr, "--creds 需要用户名与密码两个参数")

		return 2
	}

	if mode == "creds-fail" {
		fmt.Fprintf(os.Stderr, "cannot save credentials for %s with password %s\n", credentialArgs[0], credentialArgs[1])

		return 1
	}

	if mode == "creds-silent" {
		return 0
	}

	if err := applyFakeAppsFile(settings["file_apps"]); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to apply config: %v\n", err)

		return 0
	}

	content, err := json.Marshal(fakeState{Username: credentialArgs[0], Password: credentialArgs[1]})

	if err != nil {
		return 1
	}

	if err := os.WriteFile(settings["credentials_file"], content, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	return 0
}

// applyFakeAppsFile 与 Sunshine 一致：应用清单不存在时按当前工作目录相对路径复制默认清单，找不到则返回文件系统错误。
func applyFakeAppsFile(appsFile string) error {
	if appsFile == "" {
		return nil
	}

	if _, err := os.Stat(appsFile); err == nil {
		return nil
	}

	content, err := os.ReadFile(fakeAppsRelativePath)

	if err != nil {
		return fmt.Errorf("filesystem error: cannot copy file [%s] to [%s]: %w", fakeAppsRelativePath, appsFile, err)
	}

	return os.WriteFile(appsFile, content, 0o600)
}

// fakeServer 保存替身的内存状态。
type fakeServer struct {
	mutex     sync.Mutex
	state     fakeState
	pinPath   string
	closePath string
	clients   []PairedClient
}

// serveFakeSunshine 在 bind_address 的 port 与 port+1 上提供 serverinfo 与管理接口，直到被结束。
func serveFakeSunshine(configFile string, settings map[string]string) int {
	var port int

	if _, err := fmt.Sscanf(settings["port"], "%d", &port); err != nil {
		fmt.Fprintln(os.Stderr, "port 配置无效")

		return 2
	}

	content, err := os.ReadFile(settings["credentials_file"])

	if err != nil {
		fmt.Fprintln(os.Stderr, "没有凭据文件", err)

		return 2
	}

	server := &fakeServer{
		pinPath:   filepath.Join(filepath.Dir(configFile), "fake-pins.jsonl"),
		closePath: filepath.Join(filepath.Dir(configFile), "fake-closes.log"),
		clients:   []PairedClient{{Name: "Laptop", UUID: "uuid-1"}, {Name: "Phone", UUID: "uuid-2"}},
	}

	if err := json.Unmarshal(content, &server.state); err != nil {
		return 2
	}

	certificate, err := loadOrCreateFakeCertificate(settings["cert"], settings["pkey"])

	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 2
	}

	bindAddress := settings["bind_address"]

	plainListener, err := net.Listen("tcp", net.JoinHostPort(bindAddress, fmt.Sprint(port)))

	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 2
	}

	secureListener, err := tls.Listen("tcp", net.JoinHostPort(bindAddress, fmt.Sprint(port+1)), &tls.Config{Certificates: []tls.Certificate{certificate}})

	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 2
	}

	plainMux := http.NewServeMux()
	plainMux.HandleFunc("/serverinfo", server.handleServerInfo)

	secureMux := http.NewServeMux()
	secureMux.HandleFunc("/api/pin", server.requireAuth(server.handlePin))
	secureMux.HandleFunc("/api/clients/list", server.requireAuth(server.handleClientList))
	secureMux.HandleFunc("/api/clients/unpair", server.requireAuth(server.handleUnpair))
	secureMux.HandleFunc("/api/clients/unpair-all", server.requireAuth(server.handleUnpairAll))
	secureMux.HandleFunc("/api/apps/close", server.requireAuth(server.handleCloseApp))

	go func() {
		_ = http.Serve(plainListener, plainMux)
	}()

	go func() {
		_ = http.Serve(secureListener, secureMux)
	}()

	crashPath := filepath.Join(filepath.Dir(configFile), "fake-crash")

	for {
		if _, err := os.Stat(crashPath); err == nil {
			return 9
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// handleServerInfo 返回与 Sunshine 同形的 serverinfo XML。
func (server *fakeServer) handleServerInfo(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/xml")
	_, _ = fmt.Fprint(writer, `<?xml version="1.0" encoding="utf-8"?><root status_code="200"><hostname>DeskLink</hostname><appversion>7.1.431.-1</appversion><uniqueid>FAKE-ID</uniqueid><HttpsPort>47984</HttpsPort><ServerCodecModeSupport>259</ServerCodecModeSupport><MaxLumaPixelsHEVC>1869449984</MaxLumaPixelsHEVC><PairStatus>0</PairStatus><currentgame>0</currentgame><state>SUNSHINE_SERVER_FREE</state></root>`)
}

// requireAuth 校验 Basic 认证凭据与 --creds 写入的一致。
func (server *fakeServer) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		username, password, found := request.BasicAuth()

		if !found || username != server.state.Username || password != server.state.Password {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)

			return
		}

		next(writer, request)
	}
}

// fakePairingID 是假 Sunshine 返回的待配对请求编号，格式与真实 Sunshine 一致。
const fakePairingID = "0123456789abcdef0123456789abcdef"

// fakePinPattern 与 Sunshine 一致，PIN 必须是 4 位数字。
var fakePinPattern = regexp.MustCompile(`^[0-9]{4}$`)

// handlePin 处理待配对列表与 PIN 提交。
func (server *fakeServer) handlePin(writer http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodGet {
		_, _ = fmt.Fprint(writer, `{"pairings":[{"address":"127.0.0.1","id":"`+fakePairingID+`","name":"Pending Mac"}]}`)

		return
	}

	var body map[string]string

	if err := json.NewDecoder(request.Body).Decode(&body); err != nil || !fakePinPattern.MatchString(body["pin"]) || body["pairing_id"] == "" || body["name"] == "" {
		http.Error(writer, "bad request", http.StatusBadRequest)

		return
	}

	if body["pairing_id"] == "unknown" {
		_, _ = fmt.Fprint(writer, `{"status":false,"error":"no such pairing"}`)

		return
	}

	server.mutex.Lock()
	defer server.mutex.Unlock()

	content, _ := json.Marshal(body)

	file, err := os.OpenFile(server.pinPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)

	if err == nil {
		_, _ = file.Write(append(content, '\n'))
		_ = file.Close()
	}

	_, _ = fmt.Fprint(writer, `{"status":true}`)
}

// handleClientList 返回已配对客户端。
func (server *fakeServer) handleClientList(writer http.ResponseWriter, _ *http.Request) {
	server.mutex.Lock()
	defer server.mutex.Unlock()

	content, _ := json.Marshal(map[string]any{"named_certs": server.clients, "status": "true"})

	_, _ = writer.Write(content)
}

// handleUnpair 删除指定 uuid 的客户端。
func (server *fakeServer) handleUnpair(writer http.ResponseWriter, request *http.Request) {
	var body map[string]string

	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		http.Error(writer, "bad request", http.StatusBadRequest)

		return
	}

	server.mutex.Lock()
	defer server.mutex.Unlock()

	remaining := make([]PairedClient, 0, len(server.clients))

	for _, client := range server.clients {
		if client.UUID != body["uuid"] {
			remaining = append(remaining, client)
		}
	}

	server.clients = remaining

	_, _ = fmt.Fprint(writer, `{"status":true}`)
}

// handleUnpairAll 清空已配对客户端。
func (server *fakeServer) handleUnpairAll(writer http.ResponseWriter, _ *http.Request) {
	server.mutex.Lock()
	defer server.mutex.Unlock()

	server.clients = nil

	_, _ = fmt.Fprint(writer, `{"status":true}`)
}

// handleCloseApp 只接受 POST，并记录一次结束串流调用。
func (server *fakeServer) handleCloseApp(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)

		return
	}

	server.mutex.Lock()
	defer server.mutex.Unlock()

	file, err := os.OpenFile(server.closePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)

	if err == nil {
		_, _ = file.WriteString("close\n")
		_ = file.Close()
	}

	_, _ = fmt.Fprint(writer, `{"status":true}`)
}

// loadOrCreateFakeCertificate 读取证书文件，不存在时生成自签证书并写入 cert 与 pkey 路径。
func loadOrCreateFakeCertificate(certPath string, keyPath string) (tls.Certificate, error) {
	if _, err := os.Stat(certPath); err == nil {
		return tls.LoadX509KeyPair(certPath, keyPath)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	if err != nil {
		return tls.Certificate{}, err
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "Sunshine Gamestream Host"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)

	if err != nil {
		return tls.Certificate{}, err
	}

	keyDER, err := x509.MarshalECPrivateKey(key)

	if err != nil {
		return tls.Certificate{}, err
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		return tls.Certificate{}, err
	}

	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return tls.Certificate{}, err
	}

	return tls.X509KeyPair(certPEM, keyPEM)
}
