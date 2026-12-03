// Package proto 实现最底层的帧编解码与 TLV 读写，不感知业务语义。
//
// 帧格式（实测）：
//
//	+--------+--------+--------+--------+--------+-----+
//	| u16 BE | u32 BE | u8     | u32 BE |  body        |
//	|  len   |  seq   |  type  |  ack   | (可能混淆)   |
//	+--------+--------+--------+--------+--------+-----+
//
// len = 9 + len(body)，不含自身这 2 字节。
package proto

import (
	"encoding/binary"

	"mouding/global"
)

// ParseStatus 表示切帧结果。
type ParseStatus int

const (
	// NeedMore 数据不够，继续读。
	NeedMore ParseStatus = iota
	// FrameOK 成功切出一帧。
	FrameOK
	// Corrupt 长度非法，说明流已错位。
	Corrupt
)

// Frame 是一帧的结构化表示；Body 为已解密的报文体。
type Frame struct {
	Seq  uint32
	Type byte
	Ack  uint32
	Body []byte
}

// Len 返回整帧长度（含 2 字节长度前缀）。
func (f *Frame) Len() int { return 2 + global.HeaderSize + len(f.Body) }

// Encode 生成完整帧字节（body 明文，未做混淆）。
func (f *Frame) Encode() []byte {
	buf := make([]byte, 0, f.Len())
	return f.AppendTo(buf)
}

// AppendTo 追加到 dst。
func (f *Frame) AppendTo(dst []byte) []byte {
	var hdr [2 + global.HeaderSize]byte
	binary.BigEndian.PutUint16(hdr[0:2], uint16(global.HeaderSize+len(f.Body)))
	binary.BigEndian.PutUint32(hdr[2:6], f.Seq)
	hdr[6] = f.Type
	binary.BigEndian.PutUint32(hdr[7:11], f.Ack)
	dst = append(dst, hdr[:]...)
	return append(dst, f.Body...)
}

// BodyOffset 返回 body 在 Encode() 结果里的起始下标。
func BodyOffset() int { return 2 + global.HeaderSize }

// Next 从 buf 头部切出一帧。rest 为剩余字节；frame.Body 指向 buf 内部（未解密）。
func Next(buf []byte) (f Frame, rest []byte, st ParseStatus) {
	if len(buf) < 2 {
		return f, buf, NeedMore
	}
	n := int(binary.BigEndian.Uint16(buf[0:2]))
	if n < global.HeaderSize {
		return f, buf, Corrupt
	}
	total := 2 + n
	if len(buf) < total {
		return f, buf, NeedMore
	}
	f.Seq = binary.BigEndian.Uint32(buf[2:6])
	f.Type = buf[6]
	f.Ack = binary.BigEndian.Uint32(buf[7:11])
	f.Body = buf[BodyOffset():total]
	return f, buf[total:], FrameOK
}
