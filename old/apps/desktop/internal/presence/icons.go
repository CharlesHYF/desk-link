// 内嵌托盘与菜单栏使用的空闲与有会话两种图标
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package presence

import _ "embed"

//go:embed icons/tray-idle.png
var trayIdleIcon []byte

//go:embed icons/tray-active.png
var trayActiveIcon []byte

// LoadTrayIcons 返回空闲与有会话两种托盘图标的 PNG 内容。
func LoadTrayIcons() ([]byte, []byte) {
	return trayIdleIcon, trayActiveIcon
}
