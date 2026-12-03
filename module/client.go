package module

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"mouding/encrypt"
	"mouding/gameproto"
	"mouding/global"
	"mouding/logger"
	"mouding/perf"
	"mouding/proto"
)

// Client 是一条「登录会话」的生命周期封装：
//
//	Connect → Handshake（明文，拿 V1/V2 推密钥）→ Login（密文）→ KeepAlive
type Client struct {
	cfg  *global.Config
	st   *perf.Stats
	log  *slog.Logger
	conn *Conn

	hand        *gameproto.HandshakeResp
	pingCounter uint16
	nickname    string
}

// NewClient 创建客户端。
func NewClient(cfg *global.Config, st *perf.Stats) *Client {
	return &Client{
		cfg: cfg,
		st:  st,
		log: logger.With("addr", cfg.Addr()),
	}
}

// Conn 返回底层连接。
func (c *Client) Conn() *Conn { return c.conn }

// Handshake 返回握手结果（含密钥）。
func (c *Client) HandshakeResp() *gameproto.HandshakeResp { return c.hand }

// Nickname 返回登录响应里的昵称。
func (c *Client) Nickname() string { return c.nickname }

// Connect 建立 TCP 连接。
func (c *Client) Connect(ctx context.Context) error {
	conn, err := Dial(ctx, c.cfg.Addr(), c.cfg.Timeout, c.st)
	if err != nil {
		// 阶段到期导致的取消不算连接失败
		cancelled := ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
		if c.st != nil && !cancelled {
			c.st.ConnFail()
		}
		return fmt.Errorf("连接 %s 失败: %w", c.cfg.Addr(), err)
	}
	c.conn = conn
	if c.st != nil {
		c.st.ConnOK()
	}
	c.log.Debug("已连接")
	return nil
}

// Handshake 发明文握手并推导密钥。
func (c *Client) Handshake(ctx context.Context) error {
	if c.conn == nil {
		return errors.New("handshake: 尚未连接")
	}
	start := time.Now()
	// 抓包显示握手首帧 seq=0（后续 type=2 才是 seq=1）
	if err := c.conn.SendWithSeq(ctx, global.TypeUnreliable, 0, gameproto.HandshakeReq()); err != nil {
		if c.st != nil {
			c.st.HandshakeFail()
		}
		return fmt.Errorf("发送握手失败: %w", err)
	}
	for {
		f, err := c.conn.ReadFrame(ctx, c.cfg.Timeout)
		if err != nil {
			if c.st != nil {
				c.st.HandshakeFail()
			}
			return fmt.Errorf("等待握手响应失败: %w", err)
		}
		msg, err := gameproto.Parse(f.Body)
		if err != nil {
			continue
		}
		if msg.ID != global.MsgHandshakeResp {
			c.log.Debug("握手阶段收到非握手消息，忽略", "msgid", msg.ID, "name", msg.Name())
			continue
		}
		resp, err := gameproto.ParseHandshakeResp(f.Body)
		if err != nil {
			if c.st != nil {
				c.st.HandshakeFail()
			}
			return err
		}
		c.hand = resp
		c.conn.SetCipher(encrypt.New(resp.Key))
		if c.st != nil {
			c.st.HandshakeOK(time.Since(start))
		}
		c.log.Debug("握手完成",
			"v1", fmt.Sprintf("%x", resp.V1),
			"v2", fmt.Sprintf("%x", resp.V2),
			"key", fmt.Sprintf("%x", resp.Key),
			"backend", encrypt.Backend())
		return nil
	}
}

// Login 发送登录请求 + 设备上报，并等待登录响应。
func (c *Client) Login(ctx context.Context) (*gameproto.LoginResult, error) {
	if c.conn == nil || c.hand == nil {
		return nil, errors.New("login: 尚未完成握手")
	}
	start := time.Now()

	req := gameproto.NewLoginRequest(c.cfg.AccountID(), c.cfg.Token)
	req.Ticket = c.cfg.Ticket
	req.Version = c.cfg.Version
	req.Language = c.cfg.Language
	if c.cfg.Timestamp != 0 {
		req.Timestamp = c.cfg.Timestamp
	}
	if err := c.conn.Send(ctx, global.TypeUnreliable, req.Encode()); err != nil {
		if c.st != nil {
			c.st.LoginFail()
		}
		return nil, fmt.Errorf("发送登录请求失败: %w", err)
	}
	c.log.Debug("已发送登录请求", "uid", req.UID, "ver", req.Version)

	deadline := time.Now().Add(c.cfg.Timeout)
	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			if c.st != nil {
				c.st.LoginFail()
				c.st.AddTimeout("login")
			}
			return nil, errors.New("login: 等待登录响应超时")
		}
		f, err := c.conn.ReadFrame(ctx, remain)
		if err != nil {
			if c.st != nil {
				c.st.LoginFail()
			}
			return nil, fmt.Errorf("login: 读帧失败: %w", err)
		}
		msg, perr := gameproto.Parse(f.Body)
		if perr != nil {
			continue
		}
		switch msg.ID {
		case global.MsgLoginResp:
			res, err := gameproto.ParseLoginResp(f.Body)
			if err != nil {
				if c.st != nil {
					c.st.LoginFail()
				}
				return nil, err
			}
			c.nickname = res.Nickname
			if c.st != nil {
				c.st.LoginOK(time.Since(start))
			}
			c.log.Debug("登录成功", "uid", res.UID, "nickname", res.Nickname)
			_ = c.conn.SendAck(ctx)
			// 抓包顺序：先 ACK 登录响应，再发设备上报
			c.sendDeviceReport(ctx)
			return res, nil
		case global.MsgLoginError:
			le, perr := gameproto.ParseLoginError(f.Body)
			if c.st != nil {
				c.st.LoginFail()
			}
			if perr != nil {
				return nil, fmt.Errorf("login: 服务端返回错误但解析失败: %w", perr)
			}
			c.log.Warn("登录被拒绝", "code", le.Code, "body", fmt.Sprintf("%x", f.Body))
			return nil, le
		case global.MsgPing:
			// 同上：不回显，避免 ping 风暴
			continue
		default:
			c.log.Debug("登录阶段收到未处理消息", "msgid", msg.ID, "name", msg.Name(), "type", f.Type)
			if f.Type == global.TypeReliable {
				_ = c.conn.SendAck(ctx)
			}
		}
	}
}

func (c *Client) echoPing(ctx context.Context, body []byte) {
	if err := c.conn.Send(ctx, global.TypeUnreliable, body); err != nil {
		c.log.Debug("回显心跳失败", "err", err)
	}
}

// Ping 主动发送心跳。
func (c *Client) Ping(ctx context.Context) error {
	c.pingCounter += 2
	if err := c.conn.Send(ctx, global.TypeUnreliable, gameproto.Ping(c.pingCounter)); err != nil {
		return err
	}
	return nil
}

// KeepAlive 在 d 时长内维持连接：定期心跳 + 处理服务端推送，并统计消息号。
func (c *Client) KeepAlive(ctx context.Context, d, every time.Duration) {
	if d <= 0 {
		return
	}
	if every <= 0 {
		every = 3 * time.Second
	}
	end := time.Now().Add(d)
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	var mu sync.Mutex
	seen := map[uint16]int{}
	var total int
	readErr := make(chan error, 1)
	go func() {
		for {
			f, err := c.conn.ReadFrame(ctx, every*2)
			if err != nil {
				readErr <- err
				return
			}
			msg, perr := gameproto.Parse(f.Body)
			if perr != nil {
				continue
			}
			mu.Lock()
			seen[msg.ID]++
			total++
			mu.Unlock()
			c.log.Debug("收到推送", "msgid", msg.ID, "name", msg.Name(), "type", f.Type, "len", len(f.Body))
			// 心跳只统计、不回显：服务端会回显我们的 ping，回声再回显会形成放大循环。
			if f.Type == global.TypeReliable {
				_ = c.conn.SendAck(ctx)
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			c.reportSeen(seen, &mu, total)
			return
		case err := <-readErr:
			c.log.Debug("保活读循环退出", "err", err)
			c.reportSeen(seen, &mu, total)
			return
		case <-ticker.C:
			if time.Now().After(end) {
				c.reportSeen(seen, &mu, total)
				return
			}
			if err := c.Ping(ctx); err != nil {
				c.log.Debug("心跳失败", "err", err)
				return
			}
		}
	}
}

// reportSeen 输出保活期间收到的消息号分布。
func (c *Client) reportSeen(seen map[uint16]int, mu *sync.Mutex, total int) {
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		logger.Info("保活期间未收到任何推送")
		return
	}
	ids := make([]uint16, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return seen[ids[i]] > seen[ids[j]] })
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf("%s(%d)×%d", gameproto.MsgName(id), id, seen[id]))
	}
	logger.Info("保活期间收到推送", "total", total, "distinct", len(seen), "detail", strings.Join(parts, ", "))
}

// Close 关闭连接。
func (c *Client) Close() error {
	if c.conn == nil {
		return nil
	}
	_ = c.conn.SendAck(context.Background())
	return c.conn.Close()
}

// sendDeviceReport 发送设备指纹上报（msgid=1539）。
func (c *Client) sendDeviceReport(ctx context.Context) {
	dev := gameproto.NewDeviceReport(c.cfg.AccountID(), c.cfg.Token)
	dev.Ticket = c.cfg.Ticket
	dev.Version = c.cfg.Version
	if c.cfg.Timestamp != 0 {
		dev.Stamp = c.cfg.Timestamp
	}
	if err := c.conn.Send(ctx, global.TypeUnreliable, dev.Encode()); err != nil {
		c.log.Warn("发送设备上报失败", "err", err)
		return
	}
	c.log.Debug("已发送设备上报")
}

// 保证 proto 被使用（Frame 类型出现在方法返回值里时由编译器推导）。
var _ = proto.Frame{}
