// 查询 macOS 后台服务的部署与运行状态
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package macdeploy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
)

// DeployState 是后台服务的部署状态。
type DeployState string

const (
	// StateNotDeployed 表示服务程序或 plist 缺失。
	StateNotDeployed DeployState = "not-deployed"

	// StateOutdated 表示服务版本与应用不一致，或服务程序无法执行。
	StateOutdated DeployState = "outdated"

	// StateStopped 表示已部署但至少一个服务没有加载。
	StateStopped DeployState = "stopped"

	// StateReady 表示服务版本一致且两个服务都已加载。
	StateReady DeployState = "ready"

	// StateUnsupported 表示当前系统不是 macOS。
	StateUnsupported DeployState = "unsupported"
)

// DeployStatus 是一次部署状态查询的结果。
type DeployStatus struct {
	State          DeployState
	ServiceVersion string
	HasResidue     bool
}

// QueryStatus 查询部署状态；服务程序执行失败按 outdated 返回，不返回错误。
func QueryStatus(ctx context.Context, layout Layout, runner CommandRunner, expectedVersion string) (DeployStatus, error) {
	if runtime.GOOS != "darwin" {
		return DeployStatus{State: StateUnsupported}, nil
	}

	isDeployed, err := checkDeployedFiles(layout)
	if err != nil {
		return DeployStatus{}, err
	}

	if !isDeployed {
		hasResidue, residueErr := checkResidue(layout)
		if residueErr != nil {
			return DeployStatus{}, residueErr
		}

		return DeployStatus{State: StateNotDeployed, HasResidue: hasResidue}, nil
	}

	versionOutput, err := runner.Run(ctx, layout.HelperBinary(), "version")
	if err != nil {
		return DeployStatus{State: StateOutdated}, nil
	}

	serviceVersion := parseServiceVersion(versionOutput)
	if serviceVersion != expectedVersion {
		return DeployStatus{State: StateOutdated, ServiceVersion: serviceVersion}, nil
	}

	labels := []string{CoreLabel, SunshineLabel}
	for _, label := range labels {
		_, printErr := runner.Run(ctx, "launchctl", "print", "system/"+label)
		if printErr != nil {
			return DeployStatus{State: StateStopped, ServiceVersion: serviceVersion}, nil
		}
	}

	return DeployStatus{State: StateReady, ServiceVersion: serviceVersion}, nil
}

// parseServiceVersion 取输出首行并去除首尾空白。
func parseServiceVersion(output []byte) string {
	firstLine, _, _ := strings.Cut(string(output), "\n")

	return strings.TrimSpace(firstLine)
}

// checkDeployedFiles 检查服务程序与两个 plist 是否都存在。
func checkDeployedFiles(layout Layout) (bool, error) {
	requiredFiles := []string{layout.HelperBinary(), layout.CorePlist(), layout.SunshinePlist()}
	for _, requiredFile := range requiredFiles {
		isExisting, err := checkPathExists(requiredFile)
		if err != nil {
			return false, err
		}

		if !isExisting {
			return false, nil
		}
	}

	return true, nil
}

// checkResidue 检查数据目录或日志目录是否残留。
func checkResidue(layout Layout) (bool, error) {
	residuePaths := []string{layout.DataDir(), layout.LogDir()}
	for _, residuePath := range residuePaths {
		isExisting, err := checkPathExists(residuePath)
		if err != nil {
			return false, err
		}

		if isExisting {
			return true, nil
		}
	}

	return false, nil
}

// checkPathExists 判断路径是否存在，除不存在以外的错误原样返回。
func checkPathExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}

	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	return false, fmt.Errorf("检查路径 %s 失败: %w", path, err)
}
