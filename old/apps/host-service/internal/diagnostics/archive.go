// 诊断压缩包的条目写入与日志文件末尾截取
// 创建日期：2026-12-08
// 修改日期：2026-12-09

package diagnostics

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/redact"
)

// archiveBuilder 把条目写入内存中的 zip，每个条目写入前统一经 redact.RedactText 脱敏。
type archiveBuilder struct {
	buffer     bytes.Buffer
	writer     *zip.Writer
	modifiedAt time.Time
}

// newArchiveBuilder 创建压缩包写入器，modifiedAt 是全部条目的修改时间。
func newArchiveBuilder(modifiedAt time.Time) *archiveBuilder {
	builder := &archiveBuilder{modifiedAt: modifiedAt}
	builder.writer = zip.NewWriter(&builder.buffer)

	return builder
}

// AddText 脱敏文本后写入名为 name 的条目。
func (builder *archiveBuilder) AddText(name string, content string) error {
	return builder.addRedactedText(name, redact.RedactText(content))
}

func (builder *archiveBuilder) addRedactedText(name string, content string) error {
	entry, err := builder.writer.CreateHeader(&zip.FileHeader{
		Name:     name,
		Method:   zip.Deflate,
		Modified: builder.modifiedAt,
	})
	if err != nil {
		return fmt.Errorf("创建压缩包条目 %s 失败: %w", name, err)
	}

	if _, err := io.WriteString(entry, content); err != nil {
		return fmt.Errorf("写入压缩包条目 %s 失败: %w", name, err)
	}

	return nil
}

// AddJSON 把 value 序列化为带缩进的 JSON，脱敏后写入名为 name 的条目。
func (builder *archiveBuilder) AddJSON(name string, value any) error {
	content, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 %s 失败: %w", name, err)
	}

	return builder.AddText(name, string(content))
}

// Finish 关闭压缩包并返回全部字节。
func (builder *archiveBuilder) Finish() ([]byte, error) {
	if err := builder.writer.Close(); err != nil {
		return nil, fmt.Errorf("关闭压缩包失败: %w", err)
	}

	return builder.buffer.Bytes(), nil
}

// readFileTail 读取文件末尾最多 maxBytes 字节，文件更短时读取全部。
// 从偏移大于 0 处截取时丢弃第一个换行符之前的不完整行，避免截断点落在凭据字段名或 IP 中间而绕过脱敏。
func readFileTail(path string, maxBytes int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("读取文件信息失败: %w", err)
	}

	return readLogTail(file, info.Size(), maxBytes)
}

func readLogTail(file *os.File, size int64, maxBytes int64) ([]byte, error) {
	offset := int64(0)

	if size > maxBytes {
		offset = size - maxBytes
	}

	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nil, fmt.Errorf("定位文件末尾失败: %w", err)
	}

	content, err := io.ReadAll(io.LimitReader(file, maxBytes))
	if err != nil {
		return nil, fmt.Errorf("读取文件失败: %w", err)
	}

	if offset == 0 {
		return content, nil
	}

	return dropPartialFirstLine(content), nil
}

// dropPartialFirstLine 丢弃第一个换行符及其之前的内容，没有换行符时整段都是不完整行，返回空内容。
func dropPartialFirstLine(content []byte) []byte {
	newlineIndex := bytes.IndexByte(content, '\n')

	if newlineIndex < 0 {
		return []byte{}
	}

	return content[newlineIndex+1:]
}
