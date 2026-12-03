package gameproto

import (
	"mouding/global"
	"mouding/proto"
)

// Ping 构造心跳：body = 05 27 01 00 + u16 计数器（6 字节）。
func Ping(counter uint16) []byte {
	w := proto.NewWriter(6)
	w.Body(0x05, global.MsgPing)
	w.U16LE(counter)
	return w.Bytes()
}

// ParsePing 解析心跳计数器。
func ParsePing(body []byte) (uint16, bool) {
	if len(body) < 6 {
		return 0, false
	}
	_, id, err := proto.BodyPrefix(body)
	if err != nil || id != global.MsgPing {
		return 0, false
	}
	r := proto.NewReader(body[4:])
	v, err := r.U16LE()
	if err != nil {
		return 0, false
	}
	return v, true
}
