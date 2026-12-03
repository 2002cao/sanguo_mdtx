package gamecase

// 本文件是「本地模拟登录服」，只用于自测与 CI：
//   - 复刻真实协议（明文握手 → V1/V2 → 8 字节循环异或 → 登录响应）；
//   - 不连接任何真实服务器，也不包含真实账号数据。
//
// 真实目标请使用 cmd/mdtx 指向已授权环境。

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"mouding/encrypt"
	"mouding/global"
	"mouding/proto"
)

// MockOptions 控制模拟服行为。
type MockOptions struct {
	Nickname    string        // 登录响应里返回的昵称
	LoginCost   time.Duration // 模拟登录处理耗时
	RejectLogin uint16        // 非 0 时以 msgid=261 + 该错误码拒绝登录
	Verbose     bool
}

// MockServer 是模拟登录服。
type MockServer struct {
	ln   net.Listener
	opts MockOptions

	conns   atomic.Int64
	logins  atomic.Int64
	mu      sync.Mutex
	closing bool
}

// NewMockServer 在 addr 上启动模拟服；addr 传 "127.0.0.1:0" 可让系统分配端口。
func NewMockServer(addr string, opts MockOptions) (*MockServer, error) {
	if opts.Nickname == "" {
		opts.Nickname = "羊肉窖藏白酒"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	s := &MockServer{ln: ln, opts: opts}
	go s.acceptLoop()
	return s, nil
}

// Addr 返回监听地址。
func (s *MockServer) Addr() string { return s.ln.Addr().String() }

// Logins 返回已处理的登录请求数。
func (s *MockServer) Logins() int64 { return s.logins.Load() }

// Close 关闭模拟服。
func (s *MockServer) Close() error {
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	return s.ln.Close()
}

func (s *MockServer) acceptLoop() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.conns.Add(1)
		go s.handle(c)
	}
}

func (s *MockServer) handle(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(30 * time.Second))

	// 1) 读明文握手
	body, err := readFramePlain(c)
	if err != nil {
		return
	}
	msg, err := gameParse(body)
	if err != nil || msg != global.MsgHandshakeReq {
		return
	}

	// 2) 回明文握手（V1/V2 各 8 字节，末字节为 0，与真实服一致）
	v1 := []byte{0x4d, 0x37, 0xe0, 0x5e, 0x7f, 0x5e, 0x09, 0x00}
	v2 := []byte{0x1b, 0xa1, 0xd7, 0x54, 0x26, 0xcb, 0x08, 0x00}
	var hb proto.Writer
	hb.Body(0x00, global.MsgHandshakeResp)
	hb.U32LE(2)
	hb.U16LE(0)
	hb.Blob(v1)
	hb.Blob(v2)
	if err := writeFramePlain(c, global.TypeUnreliable, 0, 0, hb.Bytes()); err != nil {
		return
	}

	key, err := encrypt.DeriveKey(v1, v2)
	if err != nil {
		return
	}
	cp := encrypt.New(key)

	var seq uint32
	for {
		body, typ, rseq, err := readFrameCipher(c, cp)
		if err != nil {
			return
		}
		_ = typ
		_ = rseq
		id, err := gameParse(body)
		if err != nil {
			continue
		}
		switch id {
		case global.MsgLoginReq:
			if s.opts.LoginCost > 0 {
				time.Sleep(s.opts.LoginCost)
			}
			s.logins.Add(1)
			if s.opts.RejectLogin != 0 {
				rej := buildLoginError(s.opts.RejectLogin)
				if err := writeFrameCipher(c, cp, global.TypeReliable, seq, 0, rej); err != nil {
					return
				}
				seq++
				continue
			}
			resp := buildLoginResp(respUID(body), s.opts.Nickname)
			if err := writeFrameCipher(c, cp, global.TypeReliable, seq, 0, resp); err != nil {
				return
			}
			seq++
		case global.MsgPing:
			if err := writeFrameCipher(c, cp, global.TypeUnreliable, 1, seq, body); err != nil {
				return
			}
		case global.MsgDeviceReport:
			// 真实服会回一批推送，这里只回一个可靠空对象，用于驱动 ACK
			if err := writeFrameCipher(c, cp, global.TypeReliable, seq, 0, nil); err != nil {
				return
			}
			seq++
		}
	}
}

func gameParse(body []byte) (uint16, error) {
	if len(body) < global.BodyPrefix {
		return 0, fmt.Errorf("short body")
	}
	return binary.LittleEndian.Uint16(body[1:3]), nil
}

// respUID 从登录请求里取出账号（第 5 个长度前缀值之前是固定头）。
func respUID(body []byte) string {
	// body: 前缀4 + u16(2) + 12 保留 + u32 版本 + [u32]uid
	off := global.BodyPrefix + 2 + 12 + 4
	if off+4 > len(body) {
		return ""
	}
	n := int(binary.LittleEndian.Uint32(body[off:]))
	if off+4+n > len(body) {
		return ""
	}
	return string(body[off+4 : off+4+n])
}

// buildLoginError 构造登录拒绝：00 05 01 00 | u16 code
func buildLoginError(code uint16) []byte {
	var w proto.Writer
	w.Body(0x00, global.MsgLoginError)
	w.U16LE(code)
	return w.Bytes()
}

func buildLoginResp(uid, nick string) []byte {
	var w proto.Writer
	w.Body(0x00, global.MsgLoginResp) // 00 10 05 00
	w.U16LE(0)
	w.Raw(make([]byte, 8))
	w.Blob([]byte{0xd1, 0xe2, 0x88, 0x60, 0x10, 0x00, 0x00, 0x00})
	w.String(uid)
	w.String(nick)
	return w.Bytes()
}

// ---------- 帧读写（模拟服自带，避免依赖 module 包） ----------

func readFramePlain(c net.Conn) ([]byte, error) {
	var hdr [11]byte
	if _, err := io.ReadFull(c, hdr[:2]); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(hdr[:2]))
	if n < global.HeaderSize || n > 1<<20 {
		return nil, fmt.Errorf("bad frame len %d", n)
	}
	if _, err := io.ReadFull(c, hdr[2:11]); err != nil {
		return nil, err
	}
	body := make([]byte, n-global.HeaderSize)
	if _, err := io.ReadFull(c, body); err != nil {
		return nil, err
	}
	return body, nil
}

func readFrameCipher(c net.Conn, cp encrypt.Cipher) (body []byte, typ byte, seq uint32, err error) {
	var hdr [11]byte
	if _, err = io.ReadFull(c, hdr[:2]); err != nil {
		return
	}
	n := int(binary.BigEndian.Uint16(hdr[:2]))
	if n < global.HeaderSize || n > 1<<20 {
		err = fmt.Errorf("bad frame len %d", n)
		return
	}
	if _, err = io.ReadFull(c, hdr[2:11]); err != nil {
		return
	}
	seq = binary.BigEndian.Uint32(hdr[2:6])
	typ = hdr[6]
	body = make([]byte, n-global.HeaderSize)
	if _, err = io.ReadFull(c, body); err != nil {
		return
	}
	cp.XORInPlace(body)
	return
}

func writeFramePlain(c net.Conn, typ byte, seq, ack uint32, body []byte) error {
	f := proto.Frame{Seq: seq, Type: typ, Ack: ack, Body: body}
	_, err := c.Write(f.Encode())
	return err
}

func writeFrameCipher(c net.Conn, cp encrypt.Cipher, typ byte, seq, ack uint32, body []byte) error {
	f := proto.Frame{Seq: seq, Type: typ, Ack: ack, Body: body}
	buf := f.Encode()
	cp.XORInPlace(buf[proto.BodyOffset():])
	_, err := c.Write(buf)
	return err
}
