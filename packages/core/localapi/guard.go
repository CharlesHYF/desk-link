// 本地接口的请求来源与访问令牌校验
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package localapi

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"
)

// bearerPrefix 是 Authorization 请求头中令牌的前缀。
const bearerPrefix = "Bearer "

// allowedHostNames 是请求头 Host 允许的主机名，拒绝其他域名以防御 DNS 重绑定。
var allowedHostNames = map[string]bool{
	"127.0.0.1": true,
	"localhost": true,
	"::1":       true,
}

// NewGuard 返回校验中间件，依次检查回环来源、Host、Origin 与访问令牌，任一项不通过都不会进入 next。
func NewGuard(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !isLoopbackRemote(request.RemoteAddr) {
			http.Error(writer, "只允许本机访问", http.StatusForbidden)

			return
		}

		if !isAllowedHost(request.Host) {
			http.Error(writer, "Host 不在允许范围", http.StatusForbidden)

			return
		}

		if request.Header.Get("Origin") != "" {
			http.Error(writer, "不接受浏览器跨域请求", http.StatusForbidden)

			return
		}

		if !isTokenValid(token, request.Header.Get("Authorization")) {
			http.Error(writer, "访问令牌无效", http.StatusUnauthorized)

			return
		}

		next.ServeHTTP(writer, request)
	})
}

// isLoopbackRemote 判断连接的远端地址是否为回环地址。
func isLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)

	if err != nil {
		return false
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

// isAllowedHost 判断请求头 Host 的主机名是否在允许范围，端口不参与判断。
func isAllowedHost(hostHeader string) bool {
	hostName := hostHeader

	if host, _, err := net.SplitHostPort(hostHeader); err == nil {
		hostName = host
	}

	hostName = strings.TrimSuffix(strings.TrimPrefix(hostName, "["), "]")

	return allowedHostNames[strings.ToLower(hostName)]
}

// isTokenValid 用常量时间比较校验 Authorization 请求头中的令牌。
func isTokenValid(expectedToken string, authorization string) bool {
	if expectedToken == "" || !strings.HasPrefix(authorization, bearerPrefix) {
		return false
	}

	givenToken := strings.TrimPrefix(authorization, bearerPrefix)

	return subtle.ConstantTimeCompare([]byte(givenToken), []byte(expectedToken)) == 1
}
