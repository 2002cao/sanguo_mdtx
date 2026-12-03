package gameproto

import (
	"fmt"

	"mouding/encrypt"
	"mouding/global"
	"mouding/proto"
)

// HandshakeReq 构造客户端明文握手：
//
//	00 06 01 00 | 00 00 | [04 00 00 00]"nslg"
func HandshakeReq() []byte {
	w := proto.NewWriter(14)
	w.Body(0x00, global.MsgHandshakeReq) // 00 06 01 00
	w.U16LE(0)                           // 00 00
	w.String(global.Magic)               // 04 00 00 00 "nslg"
	return w.Bytes()
}

// HandshakeResp 是服务端明文握手解析结果。
type HandshakeResp struct {
	V1  []byte
	V2  []byte
	Key [8]byte
}

// ParseHandshakeResp 解析服务端握手并直接推导出密钥。
//
// 布局：00 06 03 00 | 02 00 00 00 | 00 00 | [08]V1 [08]V2
func ParseHandshakeResp(body []byte) (*HandshakeResp, error) {
	if len(body) < global.BodyPrefix {
		return nil, fmt.Errorf("handshake: body too short (%d)", len(body))
	}
	kind, id, _ := proto.BodyPrefix(body)
	if id != global.MsgHandshakeResp {
		return nil, fmt.Errorf("handshake: unexpected msgid %d (kind=%d)", id, kind)
	}
	// 常规布局从偏移 10 开始；失败则退回全量扫描，兼容后续版本微调。
	if r, err := handshakeAt(body, 10); err == nil {
		return r, nil
	}
	for off := global.BodyPrefix; off+12 <= len(body); off++ {
		if r, err := handshakeAt(body, off); err == nil {
			return r, nil
		}
	}
	return nil, fmt.Errorf("handshake: 未找到 V1/V2（body=%d 字节）", len(body))
}

func handshakeAt(body []byte, off int) (*HandshakeResp, error) {
	r := proto.NewReader(body[off:])
	v1, err := r.Blob()
	if err != nil {
		return nil, err
	}
	v2, err := r.Blob()
	if err != nil {
		return nil, err
	}
	if len(v1) != encrypt.KeySize || len(v2) != encrypt.KeySize {
		return nil, fmt.Errorf("handshake: 值长度非法 v1=%d v2=%d", len(v1), len(v2))
	}
	key, err := encrypt.DeriveKey(v1, v2)
	if err != nil {
		return nil, err
	}
	return &HandshakeResp{V1: append([]byte(nil), v1...), V2: append([]byte(nil), v2...), Key: key}, nil
}
