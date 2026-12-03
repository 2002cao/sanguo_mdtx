// Package tool 提供与业务无关的基础设施：令牌桶、限流器、字节工具、随机数。
//
// 分层约定：tool 只依赖标准库，可被任意上层引用。
package tool

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

// PutU16BE 写入大端 u16。
func PutU16BE(b []byte, v uint16) { binary.BigEndian.PutUint16(b, v) }

// PutU32BE 写入大端 u32。
func PutU32BE(b []byte, v uint32) { binary.BigEndian.PutUint32(b, v) }

// PutU16LE 写入小端 u16。
func PutU16LE(b []byte, v uint16) { binary.LittleEndian.PutUint16(b, v) }

// PutU32LE 写入小端 u32。
func PutU32LE(b []byte, v uint32) { binary.LittleEndian.PutUint32(b, v) }

// U16BE 读取大端 u16。
func U16BE(b []byte) uint16 { return binary.BigEndian.Uint16(b) }

// U32BE 读取大端 u32。
func U32BE(b []byte) uint32 { return binary.BigEndian.Uint32(b) }

// U16LE 读取小端 u16。
func U16LE(b []byte) uint16 { return binary.LittleEndian.Uint16(b) }

// U32LE 读取小端 u32。
func U32LE(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }

// AppendU32LE 追加小端 u32。
func AppendU32LE(dst []byte, v uint32) []byte {
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], v)
	return append(dst, tmp[:]...)
}

// AppendU16LE 追加小端 u16。
func AppendU16LE(dst []byte, v uint16) []byte {
	var tmp [2]byte
	binary.LittleEndian.PutUint16(tmp[:], v)
	return append(dst, tmp[:]...)
}

// AppendBlob 追加「u32 长度 + 内容」，即协议里的长度前缀值。
func AppendBlob(dst, payload []byte) []byte {
	dst = AppendU32LE(dst, uint32(len(payload)))
	return append(dst, payload...)
}

// Hex 返回十六进制字符串。
func Hex(b []byte) string { return hex.EncodeToString(b) }

// HexPretty 返回带分隔符的十六进制，便于日志阅读。
func HexPretty(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	parts := make([]string, len(b))
	for i, v := range b {
		parts[i] = fmt.Sprintf("%02x", v)
	}
	return strings.Join(parts, " ")
}

// HexDump 生成带偏移与 ASCII 的十六进制转储。
func HexDump(b []byte, limit int) string {
	if limit > 0 && len(b) > limit {
		b = b[:limit]
	}
	var sb strings.Builder
	for off := 0; off < len(b); off += 16 {
		end := off + 16
		if end > len(b) {
			end = len(b)
		}
		chunk := b[off:end]
		sb.WriteString(fmt.Sprintf("%04x  ", off))
		for i := 0; i < 16; i++ {
			if i < len(chunk) {
				sb.WriteString(fmt.Sprintf("%02x ", chunk[i]))
			} else {
				sb.WriteString("   ")
			}
			if i == 7 {
				sb.WriteByte(' ')
			}
		}
		sb.WriteString(" |")
		for _, c := range chunk {
			if c >= 32 && c < 127 {
				sb.WriteByte(c)
			} else {
				sb.WriteByte('.')
			}
		}
		sb.WriteString("|\n")
	}
	return sb.String()
}
