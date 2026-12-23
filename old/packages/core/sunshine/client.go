// 访问本机 Sunshine 的 serverinfo、配对 PIN 与已配对客户端接口
// 创建日期：2026-12-04
// 修改日期：2026-12-11

package sunshine

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
)

// defaultClientTimeout 是单次接口请求的默认超时。
const defaultClientTimeout = 10 * time.Second

// defaultPinTimeout 是调用方没有给出截止时间时 /api/pin 的最长等待，Sunshine 在配对全部完成或失败后才响应。
const defaultPinTimeout = 30 * time.Second

// maxResponseBytes 限制读取的响应体大小，防止异常响应占满内存。
const maxResponseBytes = 1 << 20

// maxClientNameBytes 是 Sunshine 允许的客户端名最大字节数。
const maxClientNameBytes = 128

// pinPattern 匹配 Sunshine 要求的 4 位数字 PIN。
var pinPattern = regexp.MustCompile(`^[0-9]{4}$`)

// ClientOptions 描述 Sunshine 接口客户端的连接参数。
type ClientOptions struct {
	// ServerInfoURL 是 serverinfo 所在的 HTTP 地址，如 http://127.0.0.1:48989。
	ServerInfoURL string
	// WebUIURL 是管理接口所在的 HTTPS 地址，如 https://127.0.0.1:48990。
	WebUIURL string
	// Username 与 Password 是管理接口的 Basic 认证凭据。
	Username string
	Password string
	// CertFile 是配置目录里的证书文件，管理接口证书必须与它一致。
	CertFile string
	// Timeout 为 0 时使用默认超时。
	Timeout time.Duration
}

// ServerInfo 是 /serverinfo 返回的主机信息。
type ServerInfo struct {
	Hostname               string `xml:"hostname"`
	AppVersion             string `xml:"appversion"`
	UniqueID               string `xml:"uniqueid"`
	HTTPSPort              int    `xml:"HttpsPort"`
	ServerCodecModeSupport int    `xml:"ServerCodecModeSupport"`
	MaxLumaPixelsHEVC      int    `xml:"MaxLumaPixelsHEVC"`
	PairStatus             int    `xml:"PairStatus"`
	CurrentGame            int    `xml:"currentgame"`
	State                  string `xml:"state"`
}

// PendingPairing 是等待提交 PIN 的配对请求。
type PendingPairing struct {
	PairingID string
	Name      string
	// Address 是发起配对的客户端地址，Sunshine 没有返回时为空。
	Address string
	// UniqueID 是发起配对的 Moonlight 客户端 uniqueid，只有 DeskLink 的 Sunshine 分支返回，上游版本为空。
	UniqueID string
}

// SubmitPinRequest 是提交配对 PIN 的参数。
type SubmitPinRequest struct {
	PairingID string
	PIN       string
	Name      string
}

// PairedClient 是已完成配对的客户端。
type PairedClient struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
}

// Client 是只访问本机回环地址的 Sunshine 接口客户端。
type Client struct {
	options ClientOptions
	plain   *http.Client
	secure  *http.Client
	// pairing 没有固定超时，/api/pin 要等到配对全部完成才响应，由调用方的 ctx 限定时长。
	pairing *http.Client
}

// serverInfoDocument 对应 /serverinfo 的 XML 根节点。
type serverInfoDocument struct {
	XMLName       xml.Name `xml:"root"`
	StatusCode    int      `xml:"status_code,attr"`
	StatusMessage string   `xml:"status_message,attr"`
	ServerInfo
}

// adminStatusResponse 对应管理接口响应体里的状态字段。
type adminStatusResponse struct {
	Status json.RawMessage `json:"status"`
	Error  string          `json:"error"`
}

type httpStatusError struct {
	path       string
	statusCode int
}

func (statusError httpStatusError) Error() string {
	return fmt.Sprintf("%s 返回状态码 %d: %s", statusError.path, statusError.statusCode, ErrAPIRejected)
}

func (statusError httpStatusError) Unwrap() error {
	return ErrAPIRejected
}

// NewClient 按连接参数创建客户端。
func NewClient(options ClientOptions) *Client {
	timeout := options.Timeout

	if timeout <= 0 {
		timeout = defaultClientTimeout
	}

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			// 管理接口使用 Sunshine 自签证书，改为核对证书与配置目录里的证书完全一致。
			InsecureSkipVerify:    true,
			VerifyPeerCertificate: newCertificatePinVerifier(options.CertFile),
		},
		DisableKeepAlives: true,
	}

	return &Client{
		options: options,
		plain: &http.Client{
			Timeout:   timeout,
			Transport: &http.Transport{DisableKeepAlives: true},
		},
		secure: &http.Client{
			Timeout:   timeout,
			Transport: transport,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		pairing: &http.Client{
			Transport: transport,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// NewClientForPorts 按端口组与配置目录创建客户端，地址固定为回环地址。
func NewClientForPorts(layout Layout, instance Instance, portSet ports.PortSet) *Client {
	return NewClient(ClientOptions{
		ServerInfoURL: "http://" + net.JoinHostPort(LoopbackHost, strconv.Itoa(portSet.TCP[1])),
		WebUIURL:      "https://" + net.JoinHostPort(LoopbackHost, strconv.Itoa(portSet.TCP[2])),
		Username:      instance.Username,
		Password:      instance.Password,
		CertFile:      layout.CertFile(),
	})
}

// newCertificatePinVerifier 返回核对服务端证书与证书文件一致的校验函数。
func newCertificatePinVerifier(certFile string) func([][]byte, [][]*x509.Certificate) error {
	return func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		if len(rawCerts) == 0 {
			return fmt.Errorf("服务端没有提供证书: %w", ErrCertificateMismatch)
		}

		pinned, err := readCertificateDER(certFile)

		if err != nil {
			return fmt.Errorf("读取证书文件失败 %w: %w", err, ErrCertificateMismatch)
		}

		if !bytes.Equal(pinned, rawCerts[0]) {
			return ErrCertificateMismatch
		}

		return nil
	}
}

// readCertificateDER 读取 PEM 文件中的第一张证书。
func readCertificateDER(certFile string) ([]byte, error) {
	content, err := os.ReadFile(certFile)

	if err != nil {
		return nil, err
	}

	for {
		var block *pem.Block

		block, content = pem.Decode(content)

		if block == nil {
			return nil, fmt.Errorf("证书文件没有 CERTIFICATE 块 %s", certFile)
		}

		if block.Type == "CERTIFICATE" {
			return block.Bytes, nil
		}
	}
}

// GetServerInfo 请求 /serverinfo，状态码不是 200 时返回 ErrAPIRejected。
func (client *Client) GetServerInfo(ctx context.Context) (ServerInfo, error) {
	endpoint := client.options.ServerInfoURL + "/serverinfo"

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)

	if err != nil {
		return ServerInfo{}, fmt.Errorf("创建 serverinfo 请求失败: %w", err)
	}

	body, err := client.send(client.plain, request, "/serverinfo")

	if err != nil {
		return ServerInfo{}, err
	}

	var document serverInfoDocument

	if err := xml.Unmarshal(body, &document); err != nil {
		return ServerInfo{}, fmt.Errorf("解析 serverinfo 失败: %w", err)
	}

	if document.StatusCode != http.StatusOK {
		return ServerInfo{}, fmt.Errorf("serverinfo 状态码 %d %s: %w", document.StatusCode, document.StatusMessage, ErrAPIRejected)
	}

	return document.ServerInfo, nil
}

// ListPendingPairings 请求 GET /api/pin 并取出待配对请求，响应里的 id 对应 POST 的 pairing_id。
func (client *Client) ListPendingPairings(ctx context.Context) ([]PendingPairing, error) {
	body, err := client.callAdmin(ctx, http.MethodGet, "/api/pin", nil)

	if err != nil {
		return nil, err
	}

	return parsePendingPairings(body)
}

// SubmitPin 校验参数后请求 POST /api/pin 提交配对 PIN。
func (client *Client) SubmitPin(ctx context.Context, request SubmitPinRequest) error {
	if !pinPattern.MatchString(request.PIN) {
		return ErrInvalidPin
	}

	if request.PairingID == "" {
		return fmt.Errorf("PairingID 为空: %w", ErrInvalidArgument)
	}

	if request.Name == "" || len(request.Name) > maxClientNameBytes {
		return fmt.Errorf("客户端名需要 1 到 %d 字节: %w", maxClientNameBytes, ErrInvalidArgument)
	}

	payload := map[string]string{
		"pairing_id": request.PairingID,
		"pin":        request.PIN,
		"name":       request.Name,
	}

	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultPinTimeout)
		defer cancel()
	}

	_, err := client.callAdminWith(ctx, client.pairing, http.MethodPost, "/api/pin", payload)

	return err
}

// ListClients 请求 GET /api/clients/list 并返回已配对客户端。
func (client *Client) ListClients(ctx context.Context) ([]PairedClient, error) {
	body, err := client.callAdmin(ctx, http.MethodGet, "/api/clients/list", nil)

	if err != nil {
		return nil, err
	}

	var response struct {
		NamedCerts []PairedClient `json:"named_certs"`
	}

	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("解析客户端列表失败: %w", err)
	}

	return response.NamedCerts, nil
}

// UnpairClient 请求 POST /api/clients/unpair 忘记一个客户端。
func (client *Client) UnpairClient(ctx context.Context, uuid string) error {
	if uuid == "" {
		return fmt.Errorf("uuid 为空: %w", ErrInvalidArgument)
	}

	_, err := client.callAdmin(ctx, http.MethodPost, "/api/clients/unpair", map[string]string{"uuid": uuid})

	return err
}

// UnpairAllClients 请求 POST /api/clients/unpair-all 忘记全部客户端。
func (client *Client) UnpairAllClients(ctx context.Context) error {
	_, err := client.callAdmin(ctx, http.MethodPost, "/api/clients/unpair-all", nil)

	return err
}

// CloseApp 请求 POST /api/apps/close 结束正在进行的串流，没有串流时 Sunshine 也返回成功。
func (client *Client) CloseApp(ctx context.Context) error {
	_, err := client.callAdmin(ctx, http.MethodPost, "/api/apps/close", nil)

	return err
}

// callAdmin 带 Basic 认证请求管理接口，并按响应体的 status 字段判定成功。
func (client *Client) callAdmin(ctx context.Context, method string, path string, payload any) ([]byte, error) {
	return client.callAdminWith(ctx, client.secure, method, path, payload)
}

// callAdminWith 用指定的 HTTP 客户端请求管理接口。
func (client *Client) callAdminWith(ctx context.Context, httpClient *http.Client, method string, path string, payload any) ([]byte, error) {
	var requestBody io.Reader

	if payload != nil {
		content, err := json.Marshal(payload)

		if err != nil {
			return nil, fmt.Errorf("序列化请求失败 %s: %w", path, err)
		}

		requestBody = bytes.NewReader(content)
	}

	endpoint, err := url.JoinPath(client.options.WebUIURL, path)

	if err != nil {
		return nil, fmt.Errorf("拼接接口地址失败 %s: %w", path, err)
	}

	request, err := http.NewRequestWithContext(ctx, method, endpoint, requestBody)

	if err != nil {
		return nil, fmt.Errorf("创建请求失败 %s: %w", path, err)
	}

	request.SetBasicAuth(client.options.Username, client.options.Password)

	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	body, err := client.send(httpClient, request, path)

	if err != nil {
		return nil, err
	}

	return body, validateAdminStatus(body, path)
}

// send 发送请求并读取有限大小的响应体，非 2xx 状态码返回 ErrAPIRejected。
func (client *Client) send(httpClient *http.Client, request *http.Request, path string) ([]byte, error) {
	response, err := httpClient.Do(request)

	if err != nil {
		return nil, fmt.Errorf("请求 %s 失败: %w", path, err)
	}

	defer func() {
		_ = response.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))

	if err != nil {
		return nil, fmt.Errorf("读取 %s 响应失败: %w", path, err)
	}

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, httpStatusError{
			path:       path,
			statusCode: response.StatusCode,
		}
	}

	return body, nil
}

// validateAdminStatus 响应体带 status 字段且为 false 时返回 ErrAPIRejected，不带该字段视为成功。
func validateAdminStatus(body []byte, path string) error {
	var statusResponse adminStatusResponse

	if err := json.Unmarshal(body, &statusResponse); err != nil {
		return nil
	}

	status := strings.Trim(strings.ToLower(strings.TrimSpace(string(statusResponse.Status))), `"`)

	if status != "false" {
		return nil
	}

	if statusResponse.Error != "" {
		return fmt.Errorf("%s 拒绝请求 %s: %w", path, statusResponse.Error, ErrAPIRejected)
	}

	return fmt.Errorf("%s 拒绝请求: %w", path, ErrAPIRejected)
}

// parsePendingPairings 按 Sunshine 真实契约解析 GET /api/pin 响应，格式为 {"pairings":[{"id","name","address","unique_id"}]}，unique_id 只有分支返回。
// 响应为空、不是 JSON、缺少 pairings 数组或元素缺少 id 时返回错误，不静默当作没有待配对请求。
func parsePendingPairings(body []byte) ([]PendingPairing, error) {
	trimmed := bytes.TrimSpace(body)

	if len(trimmed) == 0 {
		return nil, fmt.Errorf("待配对请求响应为空: %w", ErrUnexpectedResponse)
	}

	var response struct {
		Pairings *[]struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Address  string `json:"address"`
			UniqueID string `json:"unique_id"`
		} `json:"pairings"`
	}

	if err := json.Unmarshal(trimmed, &response); err != nil {
		return nil, fmt.Errorf("解析待配对请求失败 %w: %w", err, ErrUnexpectedResponse)
	}

	if response.Pairings == nil {
		return nil, fmt.Errorf("待配对请求响应缺少 pairings 数组: %w", ErrUnexpectedResponse)
	}

	var pairings []PendingPairing

	for _, entry := range *response.Pairings {
		if entry.ID == "" {
			return nil, fmt.Errorf("待配对请求缺少 id: %w", ErrUnexpectedResponse)
		}

		pairings = append(pairings, PendingPairing{
			PairingID: entry.ID,
			Name:      entry.Name,
			Address:   entry.Address,
			UniqueID:  entry.UniqueID,
		})
	}

	return pairings, nil
}
