// 接收控制端上传的文件，按批次预检、重名改名并保证不留下未收完的文件
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package filerecv

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// DefaultIdleTimeout 是一个 transfer 无任何活动后失效的时间。
const DefaultIdleTimeout = 10 * time.Minute

// partFileSuffix 是未收完文件的临时后缀，收完后重命名为目标名。
const partFileSuffix = ".desklink-part"

// transferIDBytes 是 transfer_id 的随机字节数，十六进制编码后长度翻倍。
const transferIDBytes = 16

// maxRenameAttempts 是为重名文件寻找可用名称的最大次数。
const maxRenameAttempts = 10000

// fileMode 是新建文件的权限。
const fileMode = 0o644

var _ remoteapi.FileReceiver = (*Receiver)(nil)

// DirectorySource 提供当前的接收目录，未设置时返回空串，由 DirectoryStore 实现。
type DirectorySource interface {
	Get() (string, error)
}

// Options 是接收器的可调项，零值字段取默认值，测试用它注入时钟与磁盘空间查询。
type Options struct {
	Now          func() time.Time
	IdleTimeout  time.Duration
	GetFreeBytes func(path string) (uint64, error)
	Logger       *slog.Logger

	// Policy 是接收目录校验策略，为 nil 时按进程身份取默认值，测试用它注入非特权策略。
	Policy *DirectoryPolicy
}

// uploadTransfer 是一次 PrepareUpload 声明的一批文件及其接收进度。
type uploadTransfer struct {
	sessionID     string
	declaredCount uint32
	declaredBytes uint64
	receivedCount uint32
	receivedBytes uint64
	folderNames   map[string]string
	lastActiveAt  time.Time
	isReceiving   bool
}

// Receiver 保存各批次的接收状态并把文件写入接收目录。
type Receiver struct {
	source       DirectorySource
	policy       directoryPolicy
	now          func() time.Time
	idleTimeout  time.Duration
	getFreeBytes func(path string) (uint64, error)
	logger       *slog.Logger

	renameAttemptLimit int
	renameMu           sync.Mutex

	mu              sync.Mutex
	activeSessionID string
	transfers       map[string]*uploadTransfer
}

// NewReceiver 创建接收器，source 提供接收目录。
func NewReceiver(source DirectorySource, options Options) *Receiver {
	receiver := &Receiver{
		source:       source,
		policy:       newDirectoryPolicy(),
		now:          options.Now,
		idleTimeout:  options.IdleTimeout,
		getFreeBytes: options.GetFreeBytes,
		logger:       options.Logger,
		transfers:    make(map[string]*uploadTransfer),

		renameAttemptLimit: maxRenameAttempts,
	}

	if options.Policy != nil {
		receiver.policy = *options.Policy
	}

	if receiver.now == nil {
		receiver.now = time.Now
	}

	if receiver.idleTimeout <= 0 {
		receiver.idleTimeout = DefaultIdleTimeout
	}

	if receiver.getFreeBytes == nil {
		receiver.getFreeBytes = getFreeBytes
	}

	if receiver.logger == nil {
		receiver.logger = slog.Default()
	}

	return receiver
}

// PrepareUpload 校验文件数量、接收目录与磁盘剩余空间，通过后返回绑定到 sessionID 的 transfer_id。
// 传入与当前不同的 sessionID 时丢弃旧会话的全部 transfer。
func (receiver *Receiver) PrepareUpload(ctx context.Context, sessionID string, fileCount uint32, totalBytes uint64) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("准备上传已取消: %w", err)
	}

	if fileCount == 0 || fileCount > transferlimit.MaxFilesPerTransfer {
		return "", fmt.Errorf("文件数量必须在 1 到 %d 之间，实际为 %d: %w", transferlimit.MaxFilesPerTransfer, fileCount, remoteapi.ErrUploadInvalid)
	}

	directory, root, err := receiver.getReceiveDirectory()

	if err != nil {
		return "", err
	}

	defer func() {
		_ = root.Close()
	}()

	freeBytes, err := receiver.getFreeBytes(directory)

	if err != nil {
		return "", err
	}

	if totalBytes > freeBytes {
		return "", fmt.Errorf("需要 %d 字节，可用 %d 字节: %w", totalBytes, freeBytes, remoteapi.ErrInsufficientSpace)
	}

	transferID, err := generateTransferID()

	if err != nil {
		return "", err
	}

	receiver.mu.Lock()
	defer receiver.mu.Unlock()

	now := receiver.now()

	receiver.switchSession(sessionID)
	receiver.removeExpiredTransfers(now)

	receiver.transfers[transferID] = &uploadTransfer{
		sessionID:     sessionID,
		declaredCount: fileCount,
		declaredBytes: totalBytes,
		folderNames:   make(map[string]string),
		lastActiveAt:  now,
	}

	return transferID, nil
}

// ReceiveFile 把 nextChunk 提供的内容写入接收目录并返回保存路径，失败时不留下未收完的文件。
func (receiver *Receiver) ReceiveFile(ctx context.Context, sessionID string, info *desklinkv1.FileInfo, nextChunk func() ([]byte, error)) (string, error) {
	if info == nil || nextChunk == nil {
		return "", fmt.Errorf("缺少文件信息: %w", remoteapi.ErrUploadInvalid)
	}

	segments, err := parseRelativePath(info.GetRelativePath())

	if err != nil {
		return "", err
	}

	directory, root, err := receiver.getReceiveDirectory()

	if err != nil {
		return "", err
	}

	defer func() {
		_ = root.Close()
	}()

	transfer, topName, err := receiver.beginFile(sessionID, info, segments, root)

	if err != nil {
		return "", err
	}

	savedPath, writtenBytes, err := receiver.writeFile(ctx, root, directory, topName, segments, info.GetSizeBytes(), nextChunk)

	receiver.finishFile(transfer, writtenBytes, err == nil)

	if err != nil {
		return "", err
	}

	return savedPath, nil
}

// getReceiveDirectory 读取接收目录，目录被删除时重新创建，并返回按策略校验过的目录句柄，调用方负责关闭。
// 未设置或目录不允许由服务写入时返回包装 ErrReceiveDirectoryNotSet 的错误。
func (receiver *Receiver) getReceiveDirectory() (string, *os.Root, error) {
	directory, err := receiver.source.Get()

	if err != nil {
		return "", nil, fmt.Errorf("读取接收目录失败: %w", err)
	}

	if directory == "" {
		return "", nil, remoteapi.ErrReceiveDirectoryNotSet
	}

	if _, err := createDirectories(directory, receiver.policy); err != nil {
		return "", nil, convertDirectoryError(err)
	}

	root, err := openReceiveRoot(directory, receiver.policy)

	if err != nil {
		return "", nil, convertDirectoryError(err)
	}

	return directory, root, nil
}

// convertDirectoryError 把 ErrDirectoryNotAllowed 转换为 ErrReceiveDirectoryNotSet，其余错误包装后返回。
func convertDirectoryError(err error) error {
	if errors.Is(err, ErrDirectoryNotAllowed) {
		return fmt.Errorf("接收目录不可用，请在设置中重新选择: %w: %w", remoteapi.ErrReceiveDirectoryNotSet, err)
	}

	return fmt.Errorf("准备接收目录失败: %w", err)
}

// beginFile 校验 transfer 与计数后标记它正在接收，并为顶层条目确定不重名的名称。
func (receiver *Receiver) beginFile(sessionID string, info *desklinkv1.FileInfo, segments []string, root *os.Root) (*uploadTransfer, string, error) {
	receiver.mu.Lock()
	defer receiver.mu.Unlock()

	transfer, err := receiver.getTransfer(sessionID, info.GetTransferId())

	if err != nil {
		return nil, "", err
	}

	if transfer.isReceiving {
		return nil, "", fmt.Errorf("同一批文件不能同时上传多个: %w", remoteapi.ErrUploadInvalid)
	}

	if transfer.receivedCount >= transfer.declaredCount {
		return nil, "", fmt.Errorf("已收文件数达到声明的 %d 个: %w", transfer.declaredCount, remoteapi.ErrUploadInvalid)
	}

	remainingBytes := transfer.declaredBytes - transfer.receivedBytes

	if info.GetSizeBytes() > remainingBytes {
		return nil, "", fmt.Errorf("累计字节将超过声明的 %d 字节: %w", transfer.declaredBytes, remoteapi.ErrUploadInvalid)
	}

	topName, err := resolveTopName(transfer, root, segments)

	if err != nil {
		return nil, "", err
	}

	transfer.isReceiving = true
	transfer.lastActiveAt = receiver.now()

	return transfer, topName, nil
}

// finishFile 结束一个文件的接收，成功时累加已收文件数与字节数。
func (receiver *Receiver) finishFile(transfer *uploadTransfer, writtenBytes uint64, isSuccess bool) {
	receiver.mu.Lock()
	defer receiver.mu.Unlock()

	transfer.isReceiving = false
	transfer.lastActiveAt = receiver.now()

	if isSuccess {
		transfer.receivedCount++
		transfer.receivedBytes += writtenBytes
	}
}

// getTransfer 按 transfer_id 查找属于 sessionID 且未过期的批次，调用方需持有锁。
func (receiver *Receiver) getTransfer(sessionID string, transferID string) (*uploadTransfer, error) {
	transfer, isFound := receiver.transfers[transferID]

	if !isFound || transfer.sessionID != sessionID {
		return nil, fmt.Errorf("transfer_id 不存在或不属于当前会话: %w", remoteapi.ErrTransferNotFound)
	}

	if !transfer.isReceiving && receiver.now().Sub(transfer.lastActiveAt) >= receiver.idleTimeout {
		delete(receiver.transfers, transferID)

		return nil, fmt.Errorf("transfer_id 已空闲超过 %s: %w", receiver.idleTimeout, remoteapi.ErrTransferNotFound)
	}

	return transfer, nil
}

// switchSession 在会话变化时丢弃旧会话的全部批次，调用方需持有锁。
func (receiver *Receiver) switchSession(sessionID string) {
	if receiver.activeSessionID == sessionID {
		return
	}

	receiver.activeSessionID = sessionID
	receiver.transfers = make(map[string]*uploadTransfer)
}

// removeExpiredTransfers 删除已空闲超时且没有在接收的批次，调用方需持有锁。
func (receiver *Receiver) removeExpiredTransfers(now time.Time) {
	for transferID, transfer := range receiver.transfers {
		if !transfer.isReceiving && now.Sub(transfer.lastActiveAt) >= receiver.idleTimeout {
			delete(receiver.transfers, transferID)
		}
	}
}

// resolveTopName 返回顶层条目在接收目录中的实际名称，文件夹在批次内只解析一次，顶层文件每次重新解析。
func resolveTopName(transfer *uploadTransfer, root *os.Root, segments []string) (string, error) {
	topName := segments[0]
	isFolder := len(segments) > 1

	if isFolder {
		resolvedName, isResolved := transfer.folderNames[topName]

		if isResolved {
			return resolvedName, nil
		}
	}

	uniqueName, err := findUniqueName(root, topName, isFolder)

	if err != nil {
		return "", err
	}

	if isFolder {
		transfer.folderNames[topName] = uniqueName
	}

	return uniqueName, nil
}

// findUniqueName 返回 root 下不存在的名称，重名时在扩展名前依次加 " (1)"、" (2)"，文件夹加在名称末尾。
func findUniqueName(root *os.Root, name string, isFolder bool) (string, error) {
	for attempt := 0; attempt < maxRenameAttempts; attempt++ {
		candidate := name

		if attempt > 0 {
			candidate = addNameSuffix(name, attempt, isFolder)
		}

		isTaken, err := isPathTaken(root, candidate)

		if err != nil {
			return "", err
		}

		if !isTaken {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("%s 的重名文件超过 %d 个: %w", name, maxRenameAttempts, remoteapi.ErrUploadInvalid)
}

// addNameSuffix 在扩展名前加 " (序号)"，文件夹或没有扩展名时加在末尾。
func addNameSuffix(name string, count int, isFolder bool) string {
	if isFolder {
		return fmt.Sprintf("%s (%d)", name, count)
	}

	extension := filepath.Ext(name)
	baseName := strings.TrimSuffix(name, extension)

	if baseName == "" {
		return fmt.Sprintf("%s (%d)", name, count)
	}

	return fmt.Sprintf("%s (%d)%s", baseName, count, extension)
}

// isPathTaken 判断 root 内目标名或它的临时文件名是否已存在，不跟随符号链接。
func isPathTaken(root *os.Root, name string) (bool, error) {
	for _, candidate := range []string{name, name + partFileSuffix} {
		isPresent, err := isEntryPresent(root, candidate)

		if err != nil || isPresent {
			return isPresent, err
		}
	}

	return false, nil
}

// isEntryPresent 判断 root 内 relativePath 是否存在，不跟随符号链接。
func isEntryPresent(root *os.Root, relativePath string) (bool, error) {
	_, err := root.Lstat(relativePath)

	if err == nil {
		return true, nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("检查 %s 是否存在失败: %w", relativePath, err)
	}

	return false, nil
}

// writeFile 经 root 创建子目录与临时文件，写完并核对字节数后重命名为不重名的目标名，任何失败都删除临时文件与新建的空目录。
// directory 只用于拼出返回给调用方的保存路径，所有写操作都限制在 root 内。
func (receiver *Receiver) writeFile(ctx context.Context, root *os.Root, directory string, topName string, segments []string, expectedBytes uint64, nextChunk func() ([]byte, error)) (string, uint64, error) {
	targetSegments := append([]string{topName}, segments[1:]...)
	relativeTarget := filepath.Join(targetSegments...)

	owner, err := getRootOwner(root)

	if err != nil {
		return "", 0, err
	}

	createdDirectories, err := createSubdirectories(root, targetSegments[:len(targetSegments)-1], owner)

	if err != nil {
		receiver.removeEmptyDirectories(root, createdDirectories)

		return "", 0, convertWriteError(err)
	}

	relativePart := relativeTarget + partFileSuffix
	writtenBytes, err := receiver.writePartFile(ctx, root, relativePart, owner, expectedBytes, nextChunk)

	if err == nil {
		relativeTarget, err = receiver.renamePartFile(root, relativePart, relativeTarget)
	}

	if err != nil {
		receiver.removeIncompleteFile(root, relativePart)
		receiver.removeEmptyDirectories(root, createdDirectories)

		return "", writtenBytes, err
	}

	return filepath.Join(directory, relativeTarget), writtenBytes, nil
}

// renamePartFile 在锁内为目标叶子文件名查找不重名的名称并重命名临时文件，返回实际保存的相对路径。
// 检查与重命名必须同锁，否则同名文件并发到达时后一个会覆盖前一个，写文件内容不在锁内。
func (receiver *Receiver) renamePartFile(root *os.Root, relativePart string, relativeTarget string) (string, error) {
	receiver.renameMu.Lock()
	defer receiver.renameMu.Unlock()

	savedTarget, err := receiver.findUniqueLeafPath(root, relativeTarget)

	if err != nil {
		return "", err
	}

	if err := root.Rename(relativePart, savedTarget); err != nil {
		return "", convertWriteError(fmt.Errorf("重命名临时文件失败: %w", err))
	}

	return savedTarget, nil
}

// findUniqueLeafPath 返回与 relativeTarget 同目录下不存在的叶子文件路径，重名时在扩展名前依次加 " (1)"、" (2)"。
// 首个候选就是本次临时文件对应的目标名，只检查目标本身，其余候选还检查它的临时文件名。
func (receiver *Receiver) findUniqueLeafPath(root *os.Root, relativeTarget string) (string, error) {
	parentDirectory := filepath.Dir(relativeTarget)
	leafName := filepath.Base(relativeTarget)

	for attempt := 0; attempt < receiver.renameAttemptLimit; attempt++ {
		candidateName := leafName

		if attempt > 0 {
			candidateName = addNameSuffix(leafName, attempt, false)
		}

		candidatePath := filepath.Join(parentDirectory, candidateName)
		isTaken, err := isEntryPresent(root, candidatePath)

		if err == nil && attempt > 0 && !isTaken {
			isTaken, err = isEntryPresent(root, candidatePath+partFileSuffix)
		}

		if err != nil {
			return "", err
		}

		if !isTaken {
			return candidatePath, nil
		}
	}

	return "", fmt.Errorf("%s 的重名文件超过 %d 个: %w", relativeTarget, receiver.renameAttemptLimit, remoteapi.ErrUploadInvalid)
}

// createSubdirectories 经 root 逐级创建 segments 对应的子目录，返回本次新建目录相对 root 的路径。
// 先 Mkdir 再区分已存在，已存在的条目必须在 root 内解析为目录，指向 root 之外的链接会被 os.Root 拒绝。
func createSubdirectories(root *os.Root, segments []string, owner fileOwner) ([]string, error) {
	createdDirectories := make([]string, 0, len(segments))
	relativeDirectory := ""

	for _, segment := range segments {
		relativeDirectory = filepath.Join(relativeDirectory, segment)
		err := root.Mkdir(relativeDirectory, directoryMode)

		if errors.Is(err, fs.ErrExist) {
			info, statErr := root.Stat(relativeDirectory)

			if statErr != nil {
				return createdDirectories, fmt.Errorf("检查目录 %s 失败: %w", relativeDirectory, statErr)
			}

			if !info.IsDir() {
				return createdDirectories, fmt.Errorf("%s 不是目录", relativeDirectory)
			}

			continue
		}

		if err != nil {
			return createdDirectories, fmt.Errorf("创建目录 %s 失败: %w", relativeDirectory, err)
		}

		createdDirectories = append(createdDirectories, relativeDirectory)

		if err := applyDirectoryOwner(root, relativeDirectory, owner); err != nil {
			return createdDirectories, err
		}
	}

	return createdDirectories, nil
}

// writePartFile 把分块写入 root 内的临时文件，写入前后都检查 ctx，实收字节必须等于 expectedBytes。
func (receiver *Receiver) writePartFile(ctx context.Context, root *os.Root, relativePart string, owner fileOwner, expectedBytes uint64, nextChunk func() ([]byte, error)) (uint64, error) {
	file, err := root.OpenFile(relativePart, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)

	if err != nil {
		return 0, convertWriteError(fmt.Errorf("创建临时文件失败: %w", err))
	}

	var writtenBytes uint64

	copyErr := copyChunks(ctx, file, nextChunk, expectedBytes, &writtenBytes)

	if copyErr == nil && writtenBytes != expectedBytes {
		copyErr = fmt.Errorf("实收 %d 字节，size_bytes 声明 %d 字节: %w", writtenBytes, expectedBytes, remoteapi.ErrUploadInvalid)
	}

	if copyErr == nil {
		copyErr = applyFileOwner(file, owner)
	}

	closeErr := file.Close()

	if copyErr == nil && closeErr != nil {
		copyErr = convertWriteError(fmt.Errorf("关闭临时文件失败: %w", closeErr))
	}

	return writtenBytes, copyErr
}

// copyChunks 循环读取分块写入 file 直到 io.EOF，累计字节超过 expectedBytes 时立即拒绝。
func copyChunks(ctx context.Context, file *os.File, nextChunk func() ([]byte, error), expectedBytes uint64, writtenBytes *uint64) error {
	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("接收已取消: %w", err)
		}

		chunk, readErr := nextChunk()

		if len(chunk) > 0 {
			if uint64(len(chunk)) > expectedBytes-*writtenBytes {
				return fmt.Errorf("实收字节超过 size_bytes 声明的 %d 字节: %w", expectedBytes, remoteapi.ErrUploadInvalid)
			}

			writtenCount, err := file.Write(chunk)
			*writtenBytes += uint64(writtenCount)

			if err != nil {
				return convertWriteError(fmt.Errorf("写入文件失败: %w", err))
			}
		}

		if errors.Is(readErr, io.EOF) {
			return nil
		}

		if readErr != nil {
			return fmt.Errorf("读取上传数据失败: %w", readErr)
		}
	}
}

// convertWriteError 把磁盘写满转换为 ErrInsufficientSpace，其余错误原样返回。
func convertWriteError(err error) error {
	if isNoSpaceError(err) {
		return fmt.Errorf("写入时磁盘空间用尽: %w: %w", remoteapi.ErrInsufficientSpace, err)
	}

	return err
}

// removeIncompleteFile 删除 root 内未收完的临时文件，删除失败只记录日志。
func (receiver *Receiver) removeIncompleteFile(root *os.Root, relativePart string) {
	err := root.Remove(relativePart)

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		receiver.logger.Warn("删除未完成的上传文件失败", "path", relativePart, "error", err)
	}
}

// removeEmptyDirectories 倒序删除 root 内本次新建且仍为空的目录，非空目录说明已有其他文件，保留。
func (receiver *Receiver) removeEmptyDirectories(root *os.Root, directories []string) {
	for index := len(directories) - 1; index >= 0; index-- {
		err := root.Remove(directories[index])

		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			receiver.logger.Debug("保留非空的新建目录", "path", directories[index], "error", err)
		}
	}
}

// generateTransferID 生成 16 字节随机数的十六进制串。
func generateTransferID() (string, error) {
	randomBytes := make([]byte, transferIDBytes)

	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("生成 transfer_id 失败: %w", err)
	}

	return hex.EncodeToString(randomBytes), nil
}
