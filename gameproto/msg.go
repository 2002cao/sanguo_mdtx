// Package gameproto 把 proto 层的字节流翻译成「游戏语义」的消息：
// 握手、登录、设备上报、心跳、登录响应。
//
// 所有结构体的字节布局都来自 2026-11-29 的抓包实测（见 docs/protocol.md）。
package gameproto

import (
	"fmt"

	"mouding/global"
	"mouding/proto"
)

// Kind 是 body 的第一个字节（消息大类）。
type Kind byte

const (
	KindRequest Kind = 0x00 // 请求/通知
	KindNotify  Kind = 0x01 // 事件推送
	KindDelta   Kind = 0x02 // 属性增量
	KindObject  Kind = 0x03 // 大对象
	KindState   Kind = 0x05 // 状态/心跳
)

// 消息号 → 可读名（日志用）。
var msgNames = map[uint16]string{
	global.MsgHandshakeReq:  "HandshakeReq",
	global.MsgHandshakeResp: "HandshakeResp",
	global.MsgLoginReq:      "LoginReq",
	global.MsgDeviceReport:  "DeviceReport",
	global.MsgLoginResp:     "LoginResp",
	global.MsgLoginError:    "LoginError",
	global.MsgPing:          "Ping",
	global.MsgAckNotify:     "AckNotify",
	global.MsgLuaPatch:      "LuaPatch",
}

// MsgName 返回消息号的可读名。
func MsgName(id uint16) string {
	if n, ok := msgNames[id]; ok {
		return n
	}
	return fmt.Sprintf("msgid=%d", id)
}

// Message 是解析后的 body。
type Message struct {
	Kind    byte
	ID      uint16
	Payload []byte // 4 字节前缀之后的内容
}

// Parse 解析报文体前缀。
func Parse(body []byte) (*Message, error) {
	kind, id, err := proto.BodyPrefix(body)
	if err != nil {
		return nil, err
	}
	return &Message{Kind: kind, ID: id, Payload: body[global.BodyPrefix:]}, nil
}

// Name 返回可读名。
func (m *Message) Name() string { return MsgName(m.ID) }
