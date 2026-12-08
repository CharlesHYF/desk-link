// 命令行模式判定、日志文件名、页面地址与提权判断的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLaunchMode(t *testing.T) {
	testCases := []struct {
		name         string
		args         []string
		expectedMode launchMode
	}{
		{name: "无参数为安装", args: nil, expectedMode: launchModeInstall},
		{name: "空参数列表为安装", args: []string{}, expectedMode: launchModeInstall},
		{name: "--uninstall 为卸载", args: []string{"--uninstall"}, expectedMode: launchModeUninstall},
		{name: "--uninstall --from-temp 为临时副本卸载", args: []string{"--uninstall", "--from-temp"}, expectedMode: launchModeUninstallFromTemp},
		{name: "参数顺序不影响", args: []string{"--from-temp", "--uninstall"}, expectedMode: launchModeUninstallFromTemp},
		{name: "--silent 为静默覆盖安装", args: []string{"--silent"}, expectedMode: launchModeSilentInstall},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			mode, err := parseLaunchMode(testCase.args, false)

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedMode, mode)
		})
	}
}

func TestParseLaunchModeTreatsUninstallerWithoutArgumentsAsUninstall(t *testing.T) {
	testCases := []struct {
		name         string
		args         []string
		expectedMode launchMode
	}{
		{name: "双击安装目录内的卸载程序进入卸载", args: nil, expectedMode: launchModeUninstall},
		{name: "卸载程序带 --uninstall 仍为卸载", args: []string{"--uninstall"}, expectedMode: launchModeUninstall},
		{name: "卸载程序的临时副本参数不变", args: []string{"--uninstall", "--from-temp"}, expectedMode: launchModeUninstallFromTemp},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			mode, err := parseLaunchMode(testCase.args, true)

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedMode, mode)
		})
	}
}

func TestParseLaunchModeRejectsSilentForUninstaller(t *testing.T) {
	_, err := parseLaunchMode([]string{"--silent"}, true)

	require.Error(t, err)
	assert.ErrorIs(t, err, errUnknownArgument)
}

func TestParseLaunchModeRejectsInvalidArguments(t *testing.T) {
	testCases := []struct {
		name string
		args []string
	}{
		{name: "未知参数", args: []string{"--quiet"}},
		{name: "未知参数与卸载同时出现", args: []string{"--uninstall", "--quiet"}},
		{name: "静默与卸载同时出现", args: []string{"--uninstall", "--silent"}},
		{name: "静默与临时副本同时出现", args: []string{"--silent", "--from-temp"}},
		{name: "单独的 --from-temp", args: []string{"--from-temp"}},
		{name: "位置参数", args: []string{"setup.exe"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := parseLaunchMode(testCase.args, false)

			require.Error(t, err)
			assert.ErrorIs(t, err, errUnknownArgument)
		})
	}
}

func TestBuildLogFileName(t *testing.T) {
	now := time.Date(2026, 12, 4, 9, 8, 7, 0, time.UTC)

	assert.Equal(t, "setup-20261204-090807.log", buildLogFileName(launchModeInstall, now))
	assert.Equal(t, "uninstall-20261204-090807.log", buildLogFileName(launchModeUninstall, now))
	assert.Equal(t, "uninstall-20261204-090807.log", buildLogFileName(launchModeUninstallFromTemp, now))
	assert.Equal(t, "setup-20261204-090807.log", buildLogFileName(launchModeSilentInstall, now))
}

func TestBuildPageURL(t *testing.T) {
	assert.Equal(t, "/#/installer", buildPageURL(launchModeInstall))
	assert.Equal(t, "/#/uninstaller", buildPageURL(launchModeUninstall))
	assert.Equal(t, "/#/uninstaller", buildPageURL(launchModeUninstallFromTemp))
}

func TestShouldElevate(t *testing.T) {
	assert.True(t, shouldElevate("windows", false))
	assert.False(t, shouldElevate("windows", true))
	assert.False(t, shouldElevate("darwin", false))
}
