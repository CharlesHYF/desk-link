// 本机启停的受保护运行意图、结果文件与原生客户端
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localapi

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

const (
	RuntimeWaiting    = "waiting-for-auth"
	RuntimeRetryOnly  = "waiting-for-stop-retry"
	RuntimeStarting   = "starting"
	RuntimeRunning    = "running"
	RuntimeStopping   = "stopping"
	RuntimeStopFailed = "stop-failed"
	RuntimeFailed     = "failed"

	RuntimeActiveIntent  = "active"
	RuntimeStoppedIntent = "stopped"

	RuntimeStopSucceeded    = "succeeded"
	RuntimeStopFailedResult = "failed"
	RuntimeStopTimedOut     = "timed-out"
	RuntimeStopUnverified   = "unverified"

	runtimeIntentFileName     = "runtime-intent.json"
	runtimeStopResultFileName = "runtime-stop-result.json"
	runtimeFormatVersion      = 1
	runtimeFileSizeLimit      = 64 << 10
)

// RuntimeIntent 保存本次系统运行的业务意图和最近受理的停止身份。
type RuntimeIntent struct {
	Version       int                             `json:"version"`
	BootSession   string                          `json:"boot_session"`
	DesiredState  string                          `json:"desired_state"`
	StopOperation *desklinkv1.RuntimeStopIdentity `json:"stop_operation,omitempty"`
}

// RuntimeStopStage 保存一项停止阶段的真实结果。
type RuntimeStopStage struct {
	Name    string `json:"name"`
	Result  string `json:"result"`
	Message string `json:"message,omitempty"`
}

// RuntimeStopResult 供 HTTP 关闭后读取并核对本次停止结果。
type RuntimeStopResult struct {
	Version    int                             `json:"version"`
	Operation  *desklinkv1.RuntimeStopIdentity `json:"operation"`
	StartedAt  time.Time                       `json:"started_at"`
	FinishedAt time.Time                       `json:"finished_at"`
	Result     string                          `json:"result"`
	Stages     []RuntimeStopStage              `json:"stages"`
}

// RuntimeRepository 限制生命周期文件的路径、大小与访问权限。
type RuntimeRepository struct {
	Directory          string
	ResultAccess       DiscoveryAccess
	RequireSystemOwner bool
}

// IsRuntimeID 校验运行实例、请求或操作编号的固定格式。
func IsRuntimeID(value string) bool {
	if len(value) != 2*tokenByteLength {
		return false
	}

	_, err := hex.DecodeString(value)

	return err == nil
}

// IsRuntimeStopIdentity 校验可用于核对停止结果的完整身份。
func IsRuntimeStopIdentity(operation *desklinkv1.RuntimeStopIdentity) bool {
	return IsRuntimeID(operation.GetInstanceId()) && IsRuntimeID(operation.GetRequestId()) &&
		IsRuntimeID(operation.GetOperationId()) && operation.GetProcessId() > 0 && operation.GetProcessStartedAt() > 0
}

// MatchesRuntimeStop 比较当前操作身份，避免旧成功结果被误读。
func MatchesRuntimeStop(operation, expected *desklinkv1.RuntimeStopIdentity) bool {
	return IsRuntimeStopIdentity(operation) && operation.GetInstanceId() == expected.GetInstanceId() &&
		operation.GetRequestId() == expected.GetRequestId() && operation.GetOperationId() == expected.GetOperationId() &&
		operation.GetProcessId() == expected.GetProcessId() && operation.GetProcessStartedAt() == expected.GetProcessStartedAt()
}

// ReadIntent 读取并核验已持久化的运行意图。
func (repository RuntimeRepository) ReadIntent() (RuntimeIntent, error) {
	var intent RuntimeIntent
	if err := repository.read(runtimeIntentFileName, &intent); err != nil {
		return RuntimeIntent{}, err
	}

	if intent.Version != runtimeFormatVersion || intent.BootSession == "" ||
		(intent.DesiredState != RuntimeActiveIntent && intent.DesiredState != RuntimeStoppedIntent) ||
		(intent.DesiredState == RuntimeStoppedIntent && !IsRuntimeStopIdentity(intent.StopOperation)) {
		return RuntimeIntent{}, errors.New("后台运行意图无效")
	}

	return intent, nil
}

// SaveIntent 先原子保存后台运行意图再允许调用方受理启停。
func (repository RuntimeRepository) SaveIntent(intent RuntimeIntent) error {
	intent.Version = runtimeFormatVersion

	return repository.write(runtimeIntentFileName, intent, DiscoveryAccess{})
}

// ReadStopResult 读取适用于当前停止操作的结构化结果。
func (repository RuntimeRepository) ReadStopResult() (RuntimeStopResult, error) {
	var result RuntimeStopResult
	if err := repository.read(runtimeStopResultFileName, &result); err != nil {
		return RuntimeStopResult{}, err
	}

	if result.Version != runtimeFormatVersion || !IsRuntimeStopIdentity(result.Operation) ||
		result.StartedAt.IsZero() || result.FinishedAt.Before(result.StartedAt) || len(result.Stages) == 0 ||
		(result.Result != RuntimeStopSucceeded && result.Result != RuntimeStopFailedResult &&
			result.Result != RuntimeStopTimedOut && result.Result != RuntimeStopUnverified) {
		return RuntimeStopResult{}, errors.New("后台停止结果无效")
	}

	for _, stage := range result.Stages {
		if stage.Name == "" || (result.Result == RuntimeStopSucceeded && stage.Result != RuntimeStopSucceeded) {
			return RuntimeStopResult{}, errors.New("后台停止阶段结果无效")
		}
	}

	return result, nil
}

// SaveStopResult 原子替换固定结果文件，保留结果的阶段信息。
func (repository RuntimeRepository) SaveStopResult(result RuntimeStopResult) error {
	result.Version = runtimeFormatVersion

	return repository.write(runtimeStopResultFileName, result, repository.ResultAccess)
}

// ReadRuntimeDiscovery 仅从受保护的发现文件取得回环凭据。
func (repository RuntimeRepository) ReadRuntimeDiscovery() (Discovery, error) {
	var discovery Discovery
	if err := repository.read(DiscoveryFileName, &discovery); err != nil {
		return Discovery{}, err
	}

	host, port, err := net.SplitHostPort(discovery.Address)
	portNumber, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || host != "127.0.0.1" || portErr != nil || portNumber == 0 || !IsRuntimeID(discovery.Token) {
		return Discovery{}, ErrInvalidDiscovery
	}

	return discovery, nil
}

// NewRuntimeClient 创建不跟随重定向的原生本机客户端。
func NewRuntimeClient(discovery Discovery) desklinkv1connect.RuntimeLifecycleServiceClient {
	client := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}

	return desklinkv1connect.NewRuntimeLifecycleServiceClient(client, "http://"+discovery.Address,
		connect.WithInterceptors(&tokenInterceptor{token: discovery.Token}))
}

func (repository RuntimeRepository) verifyDirectory() error {
	info, err := os.Lstat(repository.Directory)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return errors.New("后台运行目录无效")
	}

	if repository.RequireSystemOwner {
		return verifyRuntimePathTrust(repository.Directory, info)
	}

	return nil
}

// VerifyRuntimeSystemPath 核验固定路径是可由系统维护的普通文件或目录。
func VerifyRuntimeSystemPath(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() && !info.IsDir() {
		return errors.New("系统运行路径类型无效")
	}

	return verifyRuntimePathTrust(path, info)
}

func (repository RuntimeRepository) read(name string, target any) error {
	if err := repository.verifyDirectory(); err != nil {
		return err
	}

	path := filepath.Join(repository.Directory, name)
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() || info.Size() > runtimeFileSizeLimit {
		return errors.New("后台运行文件类型或大小无效")
	}

	reader, err := os.Open(path)
	if err != nil {
		return err
	}

	defer func() { _ = reader.Close() }()

	openedInfo, err := reader.Stat()
	if err != nil {
		return err
	}

	if !os.SameFile(info, openedInfo) {
		return errors.New("后台运行文件在读取时已替换")
	}

	if repository.RequireSystemOwner {
		if err := verifyRuntimePathTrust(path, openedInfo); err != nil {
			return err
		}
	}

	content, err := io.ReadAll(io.LimitReader(reader, runtimeFileSizeLimit+1))
	if err != nil {
		return err
	}

	if len(content) > runtimeFileSizeLimit {
		return errors.New("后台运行文件超过大小限制")
	}

	return json.Unmarshal(content, target)
}

func (repository RuntimeRepository) write(name string, value any, access DiscoveryAccess) error {
	if err := repository.verifyDirectory(); err != nil {
		return err
	}

	content, err := json.Marshal(value)
	if err != nil {
		return err
	}

	if len(content) > runtimeFileSizeLimit {
		return errors.New("后台运行记录超过大小限制")
	}

	file, err := os.CreateTemp(repository.Directory, "."+name+"-*")
	if err != nil {
		return err
	}

	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()

	if _, err := file.Write(content); err != nil {
		return err
	}

	if err := applyAccess(file.Name(), access); err != nil {
		return err
	}

	if err := file.Sync(); err != nil {
		return err
	}

	if err := file.Close(); err != nil {
		return err
	}

	target := filepath.Join(repository.Directory, name)

	return retryWhileFileBusy(func() error { return replaceRuntimeFile(file.Name(), target) })
}

// RuntimeStopError 汇总未核验阶段的固定名称与错误信息。
func RuntimeStopError(result RuntimeStopResult) error {
	if result.Result == RuntimeStopSucceeded {
		return nil
	}

	var messages []error
	for _, stage := range result.Stages {
		if stage.Result != RuntimeStopSucceeded {
			messages = append(messages, fmt.Errorf("%s: %s", stage.Name, stage.Message))
		}
	}

	if len(messages) == 0 {
		return errors.New("后台停止结果未核验")
	}

	return errors.Join(messages...)
}
