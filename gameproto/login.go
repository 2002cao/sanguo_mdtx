package gameproto

import (
	"fmt"
	"time"

	"mouding/global"
	"mouding/proto"
)

// LoginRequest 是登录请求（msgid=2309）。
//
// 实测布局（body 167 字节）：
//
//	00 05 09 00                      body 前缀
//	00 00                            u16
//	00 * 12                          12 字节保留
//	e2 07 00 00                      2018（协议/包版本号）
//	[u32]"BL_258494524"              账号
//	[u32]token                       32 hex 登录 token
//	[u32]ticket                      44 字节 base64 票据
//	[u32]timestamp                   4 字节时间（token 过期时间）
//	[u32]"1.39.0"                    客户端版本
//	[u32]""                          空值
//	[u32]8 字节值                    会话相关
//	[u32]"Chinese"                   语言
type LoginRequest struct {
	UID       string // 形如 BL_258494524
	Token     string
	Ticket    string
	Version   string
	Language  string
	Timestamp uint32
	Session   []byte // 8 字节；为空时填默认值
	ProtoVer  uint32 // 默认 2018
}

// NewLoginRequest 用配置填充一个默认请求。
func NewLoginRequest(uid, token string) *LoginRequest {
	return &LoginRequest{
		UID:       uid,
		Token:     token,
		Ticket:    "",
		Version:   global.DefaultVersion,
		Language:  global.DefaultLanguage,
		Timestamp: uint32(time.Now().Add(5 * time.Hour).Unix()),
		ProtoVer:  2018,
		Session:   []byte{0xd1, 0xe2, 0x88, 0x60, 0x10, 0x00, 0x00, 0x00},
	}
}

// Encode 生成完整 body（含 4 字节前缀）。
func (r *LoginRequest) Encode() []byte {
	w := proto.NewWriter(192)
	w.Body(0x00, global.MsgLoginReq) // 00 05 09 00
	w.U16LE(0)
	w.Raw(make([]byte, 12)) // 保留
	if r.ProtoVer == 0 {
		r.ProtoVer = 2018
	}
	w.U32LE(r.ProtoVer)
	w.String(r.UID)
	w.String(r.Token)
	w.String(r.Ticket)
	w.BlobU32LE(r.Timestamp)
	ver := r.Version
	if ver == "" {
		ver = global.DefaultVersion
	}
	w.String(ver)
	w.String("")
	if len(r.Session) == 8 {
		w.Blob(r.Session)
	} else {
		w.Blob([]byte{0xd1, 0xe2, 0x88, 0x60, 0x10, 0x00, 0x00, 0x00})
	}
	lang := r.Language
	if lang == "" {
		lang = global.DefaultLanguage
	}
	w.String(lang)
	return w.Bytes()
}

// LoginError 是服务端对登录请求的显式拒绝（msgid=261）。
//
// body 形如：00 05 01 00 | 0e 00  → 末尾 u16 LE 为错误码（实测 14）。
type LoginError struct {
	Code uint16
	Body []byte
}

func (e *LoginError) Error() string {
	return fmt.Sprintf("服务端拒绝登录: code=%d", e.Code)
}

// ParseLoginError 解析登录拒绝消息。
func ParseLoginError(body []byte) (*LoginError, error) {
	if len(body) < global.BodyPrefix {
		return nil, fmt.Errorf("login error: body too short")
	}
	_, id, err := proto.BodyPrefix(body)
	if err != nil {
		return nil, err
	}
	if id != global.MsgLoginError {
		return nil, fmt.Errorf("login error: unexpected msgid %d", id)
	}
	var code uint16
	if len(body) >= global.BodyPrefix+2 {
		code = uint16(body[4]) | uint16(body[5])<<8
	}
	return &LoginError{Code: code, Body: append([]byte(nil), body...)}, nil
}

// LoginResult 是登录响应（msgid=1296）里最关心的两个字段。
type LoginResult struct {
	UID      string
	Nickname string
	Body     []byte
}

// ParseLoginResp 解析登录响应里的「账号 → 昵称」。
//
// 实测布局：00 10 05 00 | … | [08]<8B> | [u32]"BL_xxx" | [u32]"昵称"
func ParseLoginResp(body []byte) (*LoginResult, error) {
	if len(body) < global.BodyPrefix {
		return nil, fmt.Errorf("login resp: body too short")
	}
	_, id, err := proto.BodyPrefix(body)
	if err != nil {
		return nil, err
	}
	if id != global.MsgLoginResp {
		return nil, fmt.Errorf("login resp: unexpected msgid %d", id)
	}
	// 从固定偏移 14 开始读三个长度前缀值
	start := 14
	if start > len(body) {
		return nil, fmt.Errorf("login resp: body too short (%d)", len(body))
	}
	r := proto.NewReader(body[start:])
	if _, err := r.Blob(); err != nil { // 8 字节会话值
		return nil, fmt.Errorf("login resp: 会话值解析失败: %w", err)
	}
	uid, err := r.String()
	if err != nil {
		return nil, fmt.Errorf("login resp: uid 解析失败: %w", err)
	}
	nick, err := r.String()
	if err != nil {
		return nil, fmt.Errorf("login resp: 昵称解析失败: %w", err)
	}
	return &LoginResult{UID: uid, Nickname: nick, Body: body}, nil
}
