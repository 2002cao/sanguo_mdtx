package proto

import (
	"encoding/binary"
	"fmt"

	"mouding/global"
)

// Writer 是协议里「长度前缀值」的构造器。
//
// 报文体由一串 [u32 LE len][value] 组成，值本身还可以再嵌套同样的结构。
type Writer struct {
	b []byte
}

// NewWriter 创建写入器；capHint 为容量预估。
func NewWriter(capHint int) *Writer {
	if capHint < 0 {
		capHint = 0
	}
	return &Writer{b: make([]byte, 0, capHint)}
}

// Raw 追加原始字节。
func (w *Writer) Raw(p []byte) *Writer { w.b = append(w.b, p...); return w }

// U8 追加单字节。
func (w *Writer) U8(v byte) *Writer { w.b = append(w.b, v); return w }

// U16LE 追加小端 u16。
func (w *Writer) U16LE(v uint16) *Writer {
	var t [2]byte
	binary.LittleEndian.PutUint16(t[:], v)
	w.b = append(w.b, t[:]...)
	return w
}

// U32LE 追加小端 u32。
func (w *Writer) U32LE(v uint32) *Writer {
	var t [4]byte
	binary.LittleEndian.PutUint32(t[:], v)
	w.b = append(w.b, t[:]...)
	return w
}

// Blob 追加 [u32 len][payload]。
func (w *Writer) Blob(p []byte) *Writer {
	w.U32LE(uint32(len(p)))
	w.b = append(w.b, p...)
	return w
}

// String 追加 [u32 len][utf8]。
func (w *Writer) String(s string) *Writer { return w.Blob([]byte(s)) }

// BlobU32LE 追加 [u32 4][u32 value]，即「4 字节长度前缀 + 4 字节值」。：[kind][msgid lo][msgid hi][0x00]。
func (w *Writer) BlobU32LE(v uint32) *Writer {
	var t [4]byte
	binary.LittleEndian.PutUint32(t[:], v)
	w.U32LE(4)
	w.b = append(w.b, t[:]...)
	return w
}

// Body 写入 body 的 4 字节前缀；kind 与 msgid 组成 [kind][msgid lo][msgid hi][0]。
func (w *Writer) Body(kind byte, msgid uint16) *Writer {
	w.b = append(w.b, kind, byte(msgid), byte(msgid>>8), 0x00)
	return w
}

// Bytes 返回底层切片（不复制）。
func (w *Writer) Bytes() []byte { return w.b }

// Len 返回当前长度。
func (w *Writer) Len() int { return len(w.b) }

// Reader 是长度前缀值的解析器。
type Reader struct {
	b   []byte
	off int
}

// NewReader 创建解析器。
func NewReader(b []byte) *Reader { return &Reader{b: b} }

// ErrShort 表示数据不足。
var ErrShort = fmt.Errorf("proto: short buffer")

// Remaining 返回剩余字节数。
func (r *Reader) Remaining() int { return len(r.b) - r.off }

// Offset 返回当前偏移。
func (r *Reader) Offset() int { return r.off }

// Rest 返回剩余字节（不复制）。
func (r *Reader) Rest() []byte { return r.b[r.off:] }

// Skip 跳过 n 字节。
func (r *Reader) Skip(n int) error {
	if n < 0 || r.off+n > len(r.b) {
		return ErrShort
	}
	r.off += n
	return nil
}

// U8 读取单字节。
func (r *Reader) U8() (byte, error) {
	if r.off+1 > len(r.b) {
		return 0, ErrShort
	}
	v := r.b[r.off]
	r.off++
	return v, nil
}

// U16LE 读取小端 u16。
func (r *Reader) U16LE() (uint16, error) {
	if r.off+2 > len(r.b) {
		return 0, ErrShort
	}
	v := binary.LittleEndian.Uint16(r.b[r.off:])
	r.off += 2
	return v, nil
}

// U32LE 读取小端 u32。
func (r *Reader) U32LE() (uint32, error) {
	if r.off+4 > len(r.b) {
		return 0, ErrShort
	}
	v := binary.LittleEndian.Uint32(r.b[r.off:])
	r.off += 4
	return v, nil
}

// Blob 读取 [u32 len][payload]。
func (r *Reader) Blob() ([]byte, error) {
	n, err := r.U32LE()
	if err != nil {
		return nil, err
	}
	if n > uint32(r.Remaining()) {
		return nil, ErrShort
	}
	v := r.b[r.off : r.off+int(n)]
	r.off += int(n)
	return v, nil
}

// String 读取 [u32 len][utf8]。
func (r *Reader) String() (string, error) {
	b, err := r.Blob()
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// BodyPrefix 解析 body 的 4 字节前缀。
func BodyPrefix(body []byte) (kind byte, msgid uint16, err error) {
	if len(body) < global.BodyPrefix {
		return 0, 0, ErrShort
	}
	return body[0], binary.LittleEndian.Uint16(body[1:3]), nil
}

// BodyPrefixBytes 生成 body 的 4 字节前缀。
func BodyPrefixBytes(kind byte, msgid uint16) []byte {
	return []byte{kind, byte(msgid), byte(msgid >> 8), 0x00}
}
