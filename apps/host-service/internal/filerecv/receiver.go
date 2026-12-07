// 接收控制端上传的文件，按批次预检、重名改名并保证不留下未收完的文件
// 创建日期：2026-12-07
// 修改日期：2026-12-07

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
	now          func() time.Time
	idleTimeout  time.Duration
	getFreeBytes func(path string) (uint64, error)
	logger       *slog.Logger

	mu              sync.Mutex
	activeSessionID string
	transfers       map[string]*uploadTransfer
}

// NewReceiver 创建接收器，source 提供接收目录。
func NewReceiver(source DirectorySource, options Options) *Receiver {
	receiver := &Receiver{
		source:       source,
		now:          options.Now,
		idleTimeout:  options.IdleTimeout,
		getFreeBytes: options.GetFreeBytes,
		logger:       options.Logger,
		transfers:    make(map[string]*uploadTransfer),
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

	directory, err := receiver.getReceiveDirectory()

	if err != nil {
		return "", err
	}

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

	directory, err := receiver.getReceiveDirectory()

	if err != nil {
		return "", err
	}

	transfer, topName, err := receiver.beginFile(sessionID, info, segments, directory)

	if err != nil {
		return "", err
	}

	savedPath, writtenBytes, err := receiver.writeFile(ctx, directory, topName, segments, info.GetSizeBytes(), nextChunk)

	receiver.finishFile(transfer, writtenBytes, err == nil)

	if err != nil {
		return "", err
	}

	return savedPath, nil
}

// getReceiveDirectory 读取接收目录并在目录被删除时重新创建，未设置返回 ErrReceiveDirectoryNotSet。
func (receiver *Receiver) getReceiveDirectory() (string, error) {
	directory, err := receiver.source.Get()

	if err != nil {
		return "", fmt.Errorf("读取接收目录失败: %w", err)
	}

	if directory == "" {
		return "", remoteapi.ErrReceiveDirectoryNotSet
	}

	if _, err := createDirectories(directory); err != nil {
		return "", fmt.Errorf("准备接收目录失败: %w", err)
	}

	return directory, nil
}

// beginFile 校验 transfer 与计数后标记它正在接收，并为顶层条目确定不重名的名称。
func (receiver *Receiver) beginFile(sessionID string, info *desklinkv1.FileInfo, segments []string, directory string) (*uploadTransfer, string, error) {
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

	topName, err := resolveTopName(transfer, directory, segments)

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
func resolveTopName(transfer *uploadTransfer, directory string, segments []string) (string, error) {
	topName := segments[0]
	isFolder := len(segments) > 1

	if isFolder {
		resolvedName, isResolved := transfer.folderNames[topName]

		if isResolved {
			return resolvedName, nil
		}
	}

	uniqueName, err := findUniqueName(directory, topName, isFolder)

	if err != nil {
		return "", err
	}

	if isFolder {
		transfer.folderNames[topName] = uniqueName
	}

	return uniqueName, nil
}

// findUniqueName 返回 directory 下不存在的名称，重名时在扩展名前依次加 " (1)"、" (2)"，文件夹加在名称末尾。
func findUniqueName(directory string, name string, isFolder bool) (string, error) {
	for attempt := 0; attempt < maxRenameAttempts; attempt++ {
		candidate := name

		if attempt > 0 {
			candidate = addNameSuffix(name, attempt, isFolder)
		}

		isTaken, err := isPathTaken(filepath.Join(directory, candidate))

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

// isPathTaken 判断目标名或它的临时文件名是否已存在。
func isPathTaken(path string) (bool, error) {
	for _, candidate := range []string{path, path + partFileSuffix} {
		_, err := os.Lstat(candidate)

		if err == nil {
			return true, nil
		}

		if !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("检查 %s 是否存在失败: %w", candidate, err)
		}
	}

	return false, nil
}

// writeFile 创建子目录与临时文件，写完并核对字节数后重命名为目标名，任何失败都删除临时文件与新建的空目录。
func (receiver *Receiver) writeFile(ctx context.Context, directory string, topName string, segments []string, expectedBytes uint64, nextChunk func() ([]byte, error)) (string, uint64, error) {
	targetSegments := append([]string{topName}, segments[1:]...)
	targetPath := filepath.Join(append([]string{directory}, targetSegments...)...)
	parentPath := filepath.Dir(targetPath)

	owner, err := getFileOwner(directory)

	if err != nil {
		return "", 0, err
	}

	createdDirectories, err := createDirectories(parentPath)

	if err != nil {
		receiver.removeEmptyDirectories(createdDirectories)

		return "", 0, convertWriteError(err)
	}

	partPath := targetPath + partFileSuffix
	writtenBytes, err := receiver.writePartFile(ctx, partPath, owner, expectedBytes, nextChunk)

	if err == nil {
		err = os.Rename(partPath, targetPath)

		if err != nil {
			err = convertWriteError(fmt.Errorf("重命名临时文件失败: %w", err))
		}
	}

	if err != nil {
		receiver.removeIncompleteFile(partPath)
		receiver.removeEmptyDirectories(createdDirectories)

		return "", writtenBytes, err
	}

	return targetPath, writtenBytes, nil
}

// writePartFile 把分块写入临时文件，写入前后都检查 ctx，实收字节必须等于 expectedBytes。
func (receiver *Receiver) writePartFile(ctx context.Context, partPath string, owner fileOwner, expectedBytes uint64, nextChunk func() ([]byte, error)) (uint64, error) {
	file, err := os.OpenFile(partPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)

	if err != nil {
		return 0, convertWriteError(fmt.Errorf("创建临时文件失败: %w", err))
	}

	var writtenBytes uint64

	copyErr := copyChunks(ctx, file, nextChunk, expectedBytes, &writtenBytes)
	closeErr := file.Close()

	if copyErr == nil && closeErr != nil {
		copyErr = convertWriteError(fmt.Errorf("关闭临时文件失败: %w", closeErr))
	}

	if copyErr == nil && writtenBytes != expectedBytes {
		copyErr = fmt.Errorf("实收 %d 字节，size_bytes 声明 %d 字节: %w", writtenBytes, expectedBytes, remoteapi.ErrUploadInvalid)
	}

	if copyErr == nil {
		copyErr = applyFileOwner(partPath, owner)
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

// removeIncompleteFile 删除未收完的临时文件，删除失败只记录日志。
func (receiver *Receiver) removeIncompleteFile(partPath string) {
	err := os.Remove(partPath)

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		receiver.logger.Warn("删除未完成的上传文件失败", "path", partPath, "error", err)
	}
}

// removeEmptyDirectories 倒序删除本次新建且仍为空的目录，非空目录说明已有其他文件，保留。
func (receiver *Receiver) removeEmptyDirectories(directories []string) {
	for index := len(directories) - 1; index >= 0; index-- {
		err := os.Remove(directories[index])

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
