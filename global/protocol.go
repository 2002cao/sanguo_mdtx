package global

// 协议常量。数值来自 2026-11-29 三段抓包的实测结果，
// 详见 docs/protocol.md 与解包报告。

// 帧类型（9 字节会话头里的 type）。
const (
	TypeReliable   byte = 1 // 顺序可靠，接收方必须 ACK
	TypeUnreliable byte = 2 // 无序号（心跳 / 大块同步 / 登录请求）
	TypeAck        byte = 3 // 纯 ACK，帧体为空
)

// 帧头长度：u32 seq + u8 type + u32 ack。
const HeaderSize = 9

// 握手魔数：客户端首帧明文 body 里携带的协议标识。
const Magic = "nslg"

// 消息号（body 里的 u16 LE）。
const (
	MsgHandshakeReq  uint16 = 0x0106 // 262  客户端明文握手
	MsgHandshakeResp uint16 = 0x0306 // 774  服务端明文握手（携带 V1/V2）
	MsgLoginReq      uint16 = 0x0905 // 2309 登录请求
	MsgDeviceReport  uint16 = 0x0603 // 1539 设备信息上报
	MsgLoginResp     uint16 = 0x0510 // 1296 登录响应
	MsgLoginError    uint16 = 0x0105 // 261  登录被拒绝（body 末尾 u16 错误码）
	MsgPing          uint16 = 0x0127 // 295  心跳
	MsgAckNotify     uint16 = 0x01F0 // 496  客户端计时上报（非必须）
	MsgLuaPatch      uint16 = 0x0215 // 533  服务端下发 Lua 热更
)

// body 的固定前缀长度：kind(1) + msgid(2, LE) + 0x00。
const BodyPrefix = 4

// 默认账号字段。
const (
	DefaultVersion  = "1.39.0"
	DefaultLanguage = "Chinese"
	DefaultChannel  = "1000005"
	DefaultCountry  = "CN"
)
