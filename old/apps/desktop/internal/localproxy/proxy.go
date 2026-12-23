// 桌面应用内转发前端对本机 LocalService 的请求，并为请求附加访问令牌
// 创建日期：2026-12-07
// 修改日期：2026-12-07

// Package localproxy 让前端页面经同源路径调用本机 desk-link 服务，令牌只留在 Go 进程内。
package localproxy

import (
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
)

// PathPrefix 是前端调用本机服务的路径前缀。
const PathPrefix = "/api/local"

// DataDirEnv 与 host-service 的数据目录环境变量同名，用来定位 local-api.json。
const DataDirEnv = "DESKLINK_DATA_DIR"

// allowedServicePath 限制只转发 LocalService 的接口。
const allowedServicePath = "/desklink.v1.LocalService/"

// ResolveDiscoveryPath 返回 local-api.json 的路径，规则与 host-service 的数据目录一致。
func ResolveDiscoveryPath() (string, error) {
	if override := os.Getenv(DataDirEnv); override != "" {
		return filepath.Join(override, localapi.DiscoveryFileName), nil
	}

	switch runtime.GOOS {
	case "windows":
		programData := os.Getenv("ProgramData")

		if programData == "" {
			return "", errors.New("环境变量 ProgramData 为空")
		}

		return filepath.Join(programData, "DeskLink", localapi.DiscoveryFileName), nil
	case "darwin":
		return filepath.Join("/Library/Application Support/DeskLink", localapi.DiscoveryFileName), nil
	default:
		configDir, err := os.UserConfigDir()

		if err != nil {
			return "", err
		}

		return filepath.Join(configDir, "DeskLink", localapi.DiscoveryFileName), nil
	}
}

// NewHandler 返回处理器：PathPrefix 下的 LocalService 请求转发到本机服务，其余请求交给 fallback。
// 每次请求都重新读取发现文件，服务重启后端口与令牌变化也能继续使用。
func NewHandler(discoveryPath string, fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.HasPrefix(request.URL.Path, PathPrefix+"/") {
			fallback.ServeHTTP(writer, request)

			return
		}

		servicePath := strings.TrimPrefix(request.URL.Path, PathPrefix)

		if !strings.HasPrefix(servicePath, allowedServicePath) || path.Clean(servicePath) != servicePath {
			http.Error(writer, "不允许访问该接口", http.StatusForbidden)

			return
		}

		discovery, err := localapi.ReadDiscovery(discoveryPath)

		if err != nil {
			http.Error(writer, "本机服务未启动", http.StatusServiceUnavailable)

			return
		}

		proxy := &httputil.ReverseProxy{
			Rewrite: func(proxyRequest *httputil.ProxyRequest) {
				proxyRequest.SetURL(&url.URL{Scheme: "http", Host: discovery.Address})
				proxyRequest.Out.URL.Path = servicePath
				proxyRequest.Out.URL.RawPath = ""
				proxyRequest.Out.Header.Del("Origin")
				proxyRequest.Out.Header.Del("Referer")
				proxyRequest.Out.Header.Set("Authorization", "Bearer "+discovery.Token)
			},
			FlushInterval: -1,
			ErrorHandler: func(errorWriter http.ResponseWriter, _ *http.Request, _ error) {
				http.Error(errorWriter, "连接本机服务失败", http.StatusBadGateway)
			},
		}

		proxy.ServeHTTP(writer, request)
	})
}
