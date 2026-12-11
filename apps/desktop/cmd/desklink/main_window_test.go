// 主窗口创建参数的单元测试
// 创建日期：2026-12-11
// 修改日期：2026-12-11

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestBuildMainWindowOptionsFixesWindowSize(t *testing.T) {
	options := buildMainWindowOptions(false)

	assert.True(t, options.DisableResize, "主窗口不允许拖动调整大小")
	assert.Equal(t, application.ButtonDisabled, options.MaximiseButtonState, "主窗口不允许最大化")
	assert.Equal(t, application.ButtonDisabled, options.FullscreenButtonState, "主窗口不允许全屏")
	assert.Equal(t, mainWindowWidth, options.Width)
	assert.Equal(t, mainWindowHeight, options.Height)
	assert.Equal(t, mainWindowWidth, options.MinWidth)
	assert.Equal(t, mainWindowHeight, options.MinHeight)
	assert.Equal(t, mainWindowWidth, options.MaxWidth)
	assert.Equal(t, mainWindowHeight, options.MaxHeight)
}

func TestBuildMainWindowOptionsKeepsHiddenFlagAndFileDrop(t *testing.T) {
	options := buildMainWindowOptions(true)

	assert.True(t, options.Hidden)
	assert.True(t, options.EnableFileDrop)
	assert.Equal(t, "/", options.URL)
}
