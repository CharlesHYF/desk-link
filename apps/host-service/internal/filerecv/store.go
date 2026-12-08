// 把文件接收目录保存在服务数据目录的 JSON 文件中
// 创建日期：2026-12-07
// 修改日期：2026-12-09

// Package filerecv 在被控端接收控制端上传的文件，保存接收目录并保证不留下未收完的文件。
package filerecv

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// DirectoryFileName 是数据目录下保存接收目录的文件名。
const DirectoryFileName = "receive-dir.json"

// storeFileMode 是接收目录记录文件的权限，仅服务账号可读写。
const storeFileMode = 0o600

// directoryMode 是新建目录的权限。
const directoryMode = 0o755

// ErrDirectoryNotAbsolute 表示设置的接收目录不是绝对路径。
var ErrDirectoryNotAbsolute = errors.New("接收目录必须是绝对路径")

// storedDirectory 是接收目录记录文件的内容。
type storedDirectory struct {
	ReceiveDirectory string `json:"receive_directory"`
}

// DirectoryStore 读写保存在 JSON 文件里的接收目录。
type DirectoryStore struct {
	path   string
	policy directoryPolicy

	mu sync.Mutex
}

// NewDirectoryStore 创建保存在 path 的接收目录记录，文件在第一次 Set 时才创建。
func NewDirectoryStore(path string) *DirectoryStore {
	return NewDirectoryStoreWithPolicy(path, newDirectoryPolicy())
}

// NewDirectoryStoreWithPolicy 与 NewDirectoryStore 相同，但使用指定的校验策略，测试用它避开进程身份判定。
func NewDirectoryStoreWithPolicy(path string, policy DirectoryPolicy) *DirectoryStore {
	return &DirectoryStore{path: path, policy: policy}
}

// Get 返回已设置的接收目录，从未设置过返回空串，记录文件损坏时返回错误。
func (store *DirectoryStore) Get() (string, error) {
	store.mu.Lock()
	defer store.mu.Unlock()

	content, err := os.ReadFile(store.path)

	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("读取接收目录记录失败: %w", err)
	}

	var stored storedDirectory

	if err := json.Unmarshal(content, &stored); err != nil {
		return "", fmt.Errorf("解析接收目录记录失败: %w", err)
	}

	return stored.ReceiveDirectory, nil
}

// Set 保存接收目录，要求绝对路径，目录不存在时创建，先写临时文件再重命名以免留下半个记录。
// 目录不允许由服务写入时返回 ErrDirectoryNotAllowed 且不写记录文件。
func (store *DirectoryStore) Set(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%q: %w", path, ErrDirectoryNotAbsolute)
	}

	cleanedPath := filepath.Clean(path)

	store.mu.Lock()
	defer store.mu.Unlock()

	if _, err := createDirectories(cleanedPath, store.policy); err != nil {
		return fmt.Errorf("创建接收目录失败: %w", err)
	}

	root, err := openReceiveRoot(cleanedPath, store.policy)

	if err != nil {
		return fmt.Errorf("校验接收目录失败: %w", err)
	}

	if err := root.Close(); err != nil {
		return fmt.Errorf("关闭接收目录失败: %w", err)
	}

	content, err := json.Marshal(storedDirectory{ReceiveDirectory: cleanedPath})

	if err != nil {
		return fmt.Errorf("编码接收目录记录失败: %w", err)
	}

	return writeFileAtomically(store.path, content)
}

// createDirectories 创建 path 及缺失的父目录，返回新建的目录。
// 先按策略校验最近一个已存在的祖先目录，再经它的目录句柄逐级创建，新目录的属主与该祖先相同。
func createDirectories(path string, policy directoryPolicy) ([]string, error) {
	missingDirectories := make([]string, 0, 2)
	existingDirectory := path

	for {
		info, err := os.Stat(existingDirectory)

		if err == nil {
			if !info.IsDir() {
				return nil, fmt.Errorf("%s 不是目录", existingDirectory)
			}

			break
		}

		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("检查目录 %s 失败: %w", existingDirectory, err)
		}

		missingDirectories = append(missingDirectories, existingDirectory)

		parentDirectory := filepath.Dir(existingDirectory)

		if parentDirectory == existingDirectory {
			return nil, fmt.Errorf("目录 %s 的根目录不存在", path)
		}

		existingDirectory = parentDirectory
	}

	if len(missingDirectories) == 0 {
		return nil, nil
	}

	root, err := openReceiveRoot(existingDirectory, policy)

	if err != nil {
		return nil, err
	}

	defer func() {
		_ = root.Close()
	}()

	owner, err := getRootOwner(root)

	if err != nil {
		return nil, err
	}

	createdDirectories := make([]string, 0, len(missingDirectories))

	for index := len(missingDirectories) - 1; index >= 0; index-- {
		directory := missingDirectories[index]
		relativeDirectory, err := filepath.Rel(existingDirectory, directory)

		if err != nil {
			return createdDirectories, fmt.Errorf("计算目录 %s 的相对路径失败: %w", directory, err)
		}

		if err := root.Mkdir(relativeDirectory, directoryMode); err != nil {
			return createdDirectories, fmt.Errorf("创建目录 %s 失败: %w", directory, err)
		}

		createdDirectories = append(createdDirectories, directory)

		if err := applyDirectoryOwner(root, relativeDirectory, owner); err != nil {
			return createdDirectories, err
		}
	}

	return createdDirectories, nil
}

// writeFileAtomically 先把内容写入同目录的临时文件，再重命名为 path。
func writeFileAtomically(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), directoryMode); err != nil {
		return fmt.Errorf("创建数据目录失败: %w", err)
	}

	temporaryFile, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")

	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}

	temporaryPath := temporaryFile.Name()

	if _, err := temporaryFile.Write(content); err != nil {
		_ = temporaryFile.Close()
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("写入临时文件失败: %w", err)
	}

	if err := temporaryFile.Close(); err != nil {
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("关闭临时文件失败: %w", err)
	}

	if err := os.Chmod(temporaryPath, storeFileMode); err != nil {
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("设置临时文件权限失败: %w", err)
	}

	if err := os.Rename(temporaryPath, path); err != nil {
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("替换接收目录记录失败: %w", err)
	}

	return nil
}
