package gameproto

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	"mouding/global"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("hex 解码失败: %v", err)
	}
	return b
}

func TestHandshakeReqMatchesCapture(t *testing.T) {
	want := mustHex(t, "000601000000040000006e736c67")
	got := HandshakeReq()
	if !bytes.Equal(got, want) {
		t.Fatalf("握手请求不符:\n got %x\nwant %x", got, want)
	}
}

func TestParseHandshakeResp(t *testing.T) {
	body := mustHex(t, "00060300020000000000080000004d37e05e7f5e0900080000001ba1d75426cb0800")
	r, err := ParseHandshakeResp(body)
	if err != nil {
		t.Fatalf("解析握手失败: %v", err)
	}
	if got := hex.EncodeToString(r.Key[:]); got != "5696370a59950100" {
		t.Fatalf("密钥不符: %s", got)
	}
	if hex.EncodeToString(r.V1) != "4d37e05e7f5e0900" || hex.EncodeToString(r.V2) != "1ba1d75426cb0800" {
		t.Fatalf("V1/V2 不符: %x %x", r.V1, r.V2)
	}
}

func TestParseHandshakeRespWrongMsgID(t *testing.T) {
	body := mustHex(t, "000601000000040000006e736c67")
	if _, err := ParseHandshakeResp(body); err == nil {
		t.Fatal("msgid 不是握手响应时应报错")
	}
}

func TestLoginRequestLayout(t *testing.T) {
	req := NewLoginRequest("BL_258494524", "D895A4D34FED8AFDFE784EEE6958FFDA")
	req.Ticket = strings.Repeat("A", 44)
	body := req.Encode()

	// 实测 body 为 167 字节
	if len(body) != 167 {
		t.Fatalf("登录请求长度 %d，期望 167", len(body))
	}
	wantPrefix := mustHex(t, "00050900")
	if !bytes.Equal(body[:4], wantPrefix) {
		t.Fatalf("前缀不符: %x", body[:4])
	}
	if !bytes.Contains(body, []byte("BL_258494524")) {
		t.Fatal("未包含账号")
	}
	if !bytes.Contains(body, []byte("1.39.0")) {
		t.Fatal("未包含版本号")
	}
	if !bytes.Contains(body, []byte("Chinese")) {
		t.Fatal("未包含语言")
	}
}

func TestParseLoginResp(t *testing.T) {
	body := mustHex(t,
		"001005000000000000000800020008000000d1e28860100000000c000000424c5f323538343934353234"+
			"12000000e7be8ae88289e7aa96e8978fe799bde98592")
	res, err := ParseLoginResp(body)
	if err != nil {
		t.Fatalf("解析登录响应失败: %v", err)
	}
	if res.UID != "BL_258494524" {
		t.Fatalf("uid 不符: %q", res.UID)
	}
	if res.Nickname != "羊肉窖藏白酒" {
		t.Fatalf("昵称不符: %q", res.Nickname)
	}
}

func TestPing(t *testing.T) {
	want := mustHex(t, "05270100ce01")
	if got := Ping(0x01ce); !bytes.Equal(got, want) {
		t.Fatalf("心跳包不符: %x", got)
	}
	c, ok := ParsePing(want)
	if !ok || c != 0x01ce {
		t.Fatalf("心跳解析失败: %v %v", c, ok)
	}
}

func TestMsgName(t *testing.T) {
	if MsgName(global.MsgLoginReq) != "LoginReq" {
		t.Fatalf("消息名错误: %s", MsgName(global.MsgLoginReq))
	}
	if !strings.Contains(MsgName(9999), "9999") {
		t.Fatal("未知消息号应带数字")
	}
}
