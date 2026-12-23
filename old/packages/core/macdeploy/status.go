// 查询 macOS 后台服务的部署与运行状态
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package macdeploy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
)

// DeployState 是后台服务的部署状态。
type DeployState string

const (
	// StateNotDeployed 表示服务程序或 plist 缺失。
	StateNotDeployed DeployState = "not-deployed"

	// StateOutdated 表示服务版本或内容与应用不一致，或服务程序无法执行。
	StateOutdated DeployState = "outdated"

	// StateStopped 表示已部署但至少一个服务没有加载。
	StateStopped DeployState = "stopped"

	// StateReady 表示服务版本与内容一致且两个服务都已加载。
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

// ExpectedService 是应用期望部署的服务程序，HelperSourcePath 为空时不比较内容。
type ExpectedService struct {
	Version          string
	HelperSourcePath string
}

// QueryStatus 查询部署状态；服务程序执行失败按 outdated 返回，不返回错误。
func QueryStatus(ctx context.Context, layout Layout, runner CommandRunner, expected ExpectedService) (DeployStatus, error) {
	if runtime.GOOS != "darwin" {
		return DeployStatus{State: StateUnsupported}, nil
	}

	record, _ := ReadInstallRecord(layout)

	isDeployed, err := checkDeployedFiles(layout, record)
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
	if serviceVersion != expected.Version {
		return DeployStatus{State: StateOutdated, ServiceVersion: serviceVersion}, nil
	}

	isSameContent, err := checkHelperContentSame(layout.HelperBinary(), expected.HelperSourcePath)
	if err != nil {
		return DeployStatus{}, err
	}

	if !isSameContent {
		return DeployStatus{State: StateOutdated, ServiceVersion: serviceVersion}, nil
	}

	labels := []string{CoreLabel}
	if !record.IsSunshineSkipped && record.SunshineUser == nil {
		labels = append(labels, SunshineLabel)
	}

	for _, label := range labels {
		_, printErr := runner.Run(ctx, "launchctl", "print", "system/"+label)
		if printErr != nil {
			return DeployStatus{State: StateStopped, ServiceVersion: serviceVersion}, nil
		}
	}

	return DeployStatus{State: StateReady, ServiceVersion: serviceVersion}, nil
}

// GetSunshineSignatureIdentity 计算已严格验签的 Sunshine 主程序标识。
func GetSunshineSignatureIdentity(path string) (string, error) {
	digest, err := computeFileDigest(path)
	if err != nil {
		return "", err
	}

	return hex.EncodeToString(digest), nil
}

// checkHelperContentSame 对比已部署与应用内服务程序的 SHA-256，开发构建版本号不变时靠它识别新构建。
// 来源路径为空时跳过比较；读取来源失败返回错误，读取已部署文件失败按内容不一致处理。
func checkHelperContentSame(deployedPath string, sourcePath string) (bool, error) {
	if sourcePath == "" {
		return true, nil
	}

	sourceDigest, err := computeFileDigest(sourcePath)
	if err != nil {
		return false, fmt.Errorf("读取应用内服务程序 %s 失败: %w", sourcePath, err)
	}

	deployedDigest, err := computeFileDigest(deployedPath)
	if err != nil {
		return false, nil
	}

	return bytes.Equal(sourceDigest, deployedDigest), nil
}

// computeFileDigest 流式读取文件并计算 SHA-256。
func computeFileDigest(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开文件 %s 失败: %w", path, err)
	}
	defer func() {
		_ = file.Close()
	}()

	hasher := sha256.New()

	_, err = io.Copy(hasher, file)
	if err != nil {
		return nil, fmt.Errorf("读取文件 %s 失败: %w", path, err)
	}

	return hasher.Sum(nil), nil
}

// parseServiceVersion 取输出首行并去除首尾空白。
func parseServiceVersion(output []byte) string {
	firstLine, _, _ := strings.Cut(string(output), "\n")

	return strings.TrimSpace(firstLine)
}

// checkDeployedFiles 检查服务程序与 plist 是否都存在，跳过 Sunshine 时不检查 Sunshine plist。
func checkDeployedFiles(layout Layout, record InstallRecord) (bool, error) {
	requiredFiles := []string{layout.HelperBinary(), layout.CorePlist()}

	switch {
	case record.IsSunshineSkipped:
	case record.SunshineUser != nil:
		requiredFiles = append(requiredFiles, layout.SunshineAgentPlist(), layout.SunshineAppBundle())
	default:
		requiredFiles = append(requiredFiles, layout.SunshinePlist())
	}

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
