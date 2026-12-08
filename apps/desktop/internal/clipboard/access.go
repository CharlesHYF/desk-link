// 本机剪贴板读写接口与 Windows 位图和 PNG 之间的格式转换
// 创建日期：2026-12-08
// 修改日期：2026-12-08

// Package clipboard 在用户会话内监测本机剪贴板变化，并与本机 desk-link 服务双向同步文本与图片。
package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

// dibHeaderMinSize 是 BITMAPINFOHEADER 的字节数，也是可解析的最小位图头。
const dibHeaderMinSize = 40

// dibCompressionRGB 与 dibCompressionBitfields 是 BITMAPINFOHEADER 的 biCompression 取值。
const (
	dibCompressionRGB       = 0
	dibCompressionBitfields = 3
)

// ErrUnsupported 表示当前系统没有剪贴板读写实现。
var ErrUnsupported = errors.New("当前系统不支持剪贴板同步")

// errDIBUnsupported 表示位图的头部、位深或压缩方式不在支持范围内。
var errDIBUnsupported = errors.New("不支持的位图格式")

// getKnownDownloadsDir 由支持已知文件夹的系统在 init 中注册，其他系统保持为空。
var getKnownDownloadsDir func() (string, error)

// Access 读写本机系统剪贴板，所有方法可被不同协程并发调用。
type Access interface {
	// GetChangeCount 获取剪贴板变化计数，内容变化后计数必定改变。
	GetChangeCount() int64
	// ReadText 读取纯文本表示，剪贴板没有文本时第二个返回值为 false。
	ReadText() (string, bool, error)
	// ReadPNG 读取 PNG 图片，剪贴板没有图片时第二个返回值为 false。
	ReadPNG() ([]byte, bool, error)
	// WriteText 用纯文本替换剪贴板内容。
	WriteText(text string) error
	// WritePNG 用 PNG 图片替换剪贴板内容。
	WritePNG(content []byte) error
}

// GetKnownDownloadsDir 获取系统登记的下载文件夹，当前系统没有登记方式时返回 ErrUnsupported。
func GetKnownDownloadsDir() (string, error) {
	if getKnownDownloadsDir == nil {
		return "", ErrUnsupported
	}

	return getKnownDownloadsDir()
}

// ConvertDIBToPNG 把剪贴板位图 CF_DIB 数据转换为 PNG，只支持 24 位与 32 位非压缩位图。
func ConvertDIBToPNG(dib []byte) ([]byte, error) {
	if len(dib) < dibHeaderMinSize {
		return nil, errDIBUnsupported
	}

	headerSize := int(binary.LittleEndian.Uint32(dib[0:4]))
	width := int(int32(binary.LittleEndian.Uint32(dib[4:8])))
	height := int(int32(binary.LittleEndian.Uint32(dib[8:12])))
	bitCount := int(binary.LittleEndian.Uint16(dib[14:16]))
	compression := binary.LittleEndian.Uint32(dib[16:20])
	isTopDown := height < 0

	if isTopDown {
		height = -height
	}

	if headerSize < dibHeaderMinSize || width <= 0 || height <= 0 {
		return nil, errDIBUnsupported
	}

	if bitCount != 24 && bitCount != 32 {
		return nil, errDIBUnsupported
	}

	if compression != dibCompressionRGB && compression != dibCompressionBitfields {
		return nil, errDIBUnsupported
	}

	pixelOffset := headerSize

	if compression == dibCompressionBitfields && headerSize == dibHeaderMinSize {
		pixelOffset += 12
	}

	bytesPerPixel := bitCount / 8
	rowStride := (width*bytesPerPixel + 3) &^ 3

	if len(dib) < pixelOffset+rowStride*height {
		return nil, errDIBUnsupported
	}

	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	hasAlpha := false

	if bitCount == 32 {
		hasAlpha = hasNonZeroAlpha(dib[pixelOffset:], width, height, rowStride)
	}

	for row := 0; row < height; row++ {
		sourceRow := height - 1 - row

		if isTopDown {
			sourceRow = row
		}

		rowStart := pixelOffset + sourceRow*rowStride

		for column := 0; column < width; column++ {
			pixelStart := rowStart + column*bytesPerPixel
			alpha := uint8(255)

			if hasAlpha {
				alpha = dib[pixelStart+3]
			}

			canvas.SetNRGBA(column, row, color.NRGBA{
				R: dib[pixelStart+2],
				G: dib[pixelStart+1],
				B: dib[pixelStart],
				A: alpha,
			})
		}
	}

	return encodePNG(canvas)
}

// ConvertPNGToDIB 把 PNG 转换为 32 位自下而上的 CF_DIB 数据，透明度写入第四个字节。
func ConvertPNGToDIB(content []byte) ([]byte, error) {
	decoded, err := png.Decode(bytes.NewReader(content))

	if err != nil {
		return nil, fmt.Errorf("解码 PNG 失败: %w", err)
	}

	bounds := decoded.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	rowStride := width * 4
	dib := make([]byte, dibHeaderMinSize+rowStride*height)

	binary.LittleEndian.PutUint32(dib[0:4], dibHeaderMinSize)
	binary.LittleEndian.PutUint32(dib[4:8], uint32(width))
	binary.LittleEndian.PutUint32(dib[8:12], uint32(height))
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], 32)
	binary.LittleEndian.PutUint32(dib[20:24], uint32(rowStride*height))

	for row := 0; row < height; row++ {
		rowStart := dibHeaderMinSize + (height-1-row)*rowStride

		for column := 0; column < width; column++ {
			pixel := color.NRGBAModel.Convert(decoded.At(bounds.Min.X+column, bounds.Min.Y+row)).(color.NRGBA)
			pixelStart := rowStart + column*4

			dib[pixelStart] = pixel.B
			dib[pixelStart+1] = pixel.G
			dib[pixelStart+2] = pixel.R
			dib[pixelStart+3] = pixel.A
		}
	}

	return dib, nil
}

// hasNonZeroAlpha 检查 32 位位图是否有任一像素的第四个字节非零，全零说明该字节不是透明度。
func hasNonZeroAlpha(pixels []byte, width int, height int, rowStride int) bool {
	for row := 0; row < height; row++ {
		for column := 0; column < width; column++ {
			if pixels[row*rowStride+column*4+3] != 0 {
				return true
			}
		}
	}

	return false
}

// encodePNG 把图像编码为 PNG 字节。
func encodePNG(canvas image.Image) ([]byte, error) {
	var buffer bytes.Buffer

	if err := png.Encode(&buffer, canvas); err != nil {
		return nil, fmt.Errorf("编码 PNG 失败: %w", err)
	}

	return buffer.Bytes(), nil
}
