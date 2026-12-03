// Package module 是「网络层」：连接管理、帧收发、会话状态（seq/ack/心跳/密钥）。
//
// 分层：module 依赖 proto / gameproto / encrypt / perf / global / logger，
// 不感知压测调度（vector）与用例（gamecase）。
package module

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"mouding/encrypt"
	"mouding/global"
	"mouding/logger"
	"mouding/perf"
	"mouding/proto"
)

// trace 控制帧级收发日志，仅在 -v 时打开（压测时应关闭，避免刷盘拖慢）。
var trace atomic.Bool

// SetTrace 打开/关闭帧级收发日志。
func SetTrace(on bool) { trace.Store(on) }

func hexHead(b []byte, n int) string {
	if len(b) > n {
		b = b[:n]
	}
	return fmt.Sprintf("%x", b)
}

// ErrCorrupt 表示流已错位。
var ErrCorrupt = errors.New("module: 帧长度非法，连接已错位")

// Conn 封装一条 TCP 连接与协议状态。
type Conn struct {
	raw net.Conn
	buf *proto.Buffer
	st  *perf.Stats

	cipherMu sync.RWMutex
	cipher   encrypt.Cipher

	writeMu sync.Mutex

	seqOut    atomic.Uint32 // 本端可靠序号
	lastRecv  atomic.Uint32 // 已收到的最大服务端序号
	lastAcked atomic.Uint32 // 已确认到服务端的序号
	hasRecv   atomic.Bool   // 是否收到过可靠帧（seq=0 是合法序号，不能用 0 当哨兵）
	acked     atomic.Bool   // 是否已发过 ACK

	closed  atomic.Bool
	readTmp []byte
}

// Dial 建立连接。
func Dial(ctx context.Context, addr string, timeout time.Duration, st *perf.Stats) (*Conn, error) {
	d := net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	raw, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if tc, ok := raw.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	return &Conn{
		raw:     raw,
		buf:     proto.NewBuffer(16 * 1024),
		st:      st,
		readTmp: make([]byte, 16*1024),
	}, nil
}

// SetCipher 设置（握手完成后）的混淆器。
func (c *Conn) SetCipher(cp encrypt.Cipher) {
	c.cipherMu.Lock()
	c.cipher = cp
	c.cipherMu.Unlock()
}

// Cipher 返回当前混淆器（握手前置 nil）。
func (c *Conn) Cipher() encrypt.Cipher {
	c.cipherMu.RLock()
	defer c.cipherMu.RUnlock()
	return c.cipher
}

// LastRecv 返回已收到的最大服务端序号。
func (c *Conn) LastRecv() uint32 { return c.lastRecv.Load() }

// Close 关闭连接。
func (c *Conn) Close() error {
	if c.closed.Swap(true) {
		return nil
	}
	return c.raw.Close()
}

func (c *Conn) deadline(ctx context.Context, timeout time.Duration) time.Time {
	dl := time.Now().Add(timeout)
	if t, ok := ctx.Deadline(); ok && t.Before(dl) {
		dl = t
	}
	return dl
}

func (c *Conn) nextSeq(typ byte) uint32 {
	switch typ {
	case global.TypeAck:
		return c.lastRecv.Load()
	case global.TypeReliable:
		return c.seqOut.Add(1)
	default: // 无序号消息固定用 1（与抓包一致）
		return 1
	}
}

func (c *Conn) ackVal(typ byte) uint32 {
	if typ == global.TypeAck {
		return c.lastRecv.Load() + 1
	}
	return c.lastRecv.Load()
}

// Send 发送一帧。body 为明文，内部按当前 cipher 混淆。
func (c *Conn) Send(ctx context.Context, typ byte, body []byte) error {
	return c.send(ctx, typ, c.nextSeq(typ), body)
}

// SendWithSeq 用显式序号发送（明文握手首帧必须 seq=0）。
func (c *Conn) SendWithSeq(ctx context.Context, typ byte, seq uint32, body []byte) error {
	return c.send(ctx, typ, seq, body)
}

func (c *Conn) send(ctx context.Context, typ byte, seq uint32, body []byte) error {
	f := proto.Frame{
		Seq:  seq,
		Type: typ,
		Ack:  c.ackVal(typ),
		Body: body,
	}
	buf := f.Encode()
	if cp := c.Cipher(); cp != nil {
		cp.XORInPlace(buf[proto.BodyOffset():])
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.raw.SetWriteDeadline(c.deadline(ctx, 5*time.Second))
	n, err := c.raw.Write(buf)
	if c.st != nil {
		c.st.AddBytesOut(n)
		if err == nil {
			c.st.AddFrameOut()
		}
	}
	if trace.Load() {
		logger.Debug("TX", "seq", f.Seq, "type", f.Type, "ack", f.Ack,
			"len", len(buf), "enc", c.Cipher() != nil, "hex", hexHead(buf, 72))
	}
	return err
}

// SendAck 发送累计 ACK。若没有新进展则跳过。
func (c *Conn) SendAck(ctx context.Context) error {
	if !c.hasRecv.Load() {
		return nil
	}
	recv := c.lastRecv.Load()
	if c.acked.Load() && c.lastAcked.Load() == recv {
		return nil
	}
	if err := c.Send(ctx, global.TypeAck, nil); err != nil {
		return err
	}
	c.lastAcked.Store(recv)
	c.acked.Store(true)
	return nil
}

// ReadFrame 读一帧并解密。timeout 作用于本次读取。
func (c *Conn) ReadFrame(ctx context.Context, timeout time.Duration) (*proto.Frame, error) {
	for {
		if f, st := c.buf.Next(); st == proto.FrameOK {
			body := make([]byte, len(f.Body))
			copy(body, f.Body)
			if cp := c.Cipher(); cp != nil {
				cp.XORInPlace(body)
			}
			f.Body = body
			if f.Type == global.TypeReliable {
				c.hasRecv.Store(true)
				for {
					cur := c.lastRecv.Load()
					if f.Seq <= cur || c.lastRecv.CompareAndSwap(cur, f.Seq) {
						break
					}
				}
			}
			if c.st != nil {
				c.st.AddFrameIn()
			}
			if trace.Load() {
				logger.Debug("RX", "seq", f.Seq, "type", f.Type, "ack", f.Ack,
					"len", len(body), "hex", hexHead(body, 96))
			}
			return &f, nil
		} else if st == proto.Corrupt {
			return nil, ErrCorrupt
		}

		if err := ctx.Err(); err != nil {
			return nil, err
		}
		_ = c.raw.SetReadDeadline(c.deadline(ctx, timeout))
		n, err := c.raw.Read(c.readTmp)
		if n > 0 {
			c.buf.Append(c.readTmp[:n])
			if c.st != nil {
				c.st.AddBytesIn(n)
			}
		}
		if err != nil {
			if isTimeout(err) {
				return nil, fmt.Errorf("读帧超时: %w", err)
			}
			return nil, err
		}
	}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
