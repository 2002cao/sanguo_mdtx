package proto

import (
	"bytes"
	"testing"

	"mouding/global"
)

func TestFrameEncodeDecode(t *testing.T) {
	f := Frame{Seq: 0x1f0, Type: global.TypeReliable, Ack: 0, Body: []byte{0x05, 0x15, 0x02, 0x00}}
	buf := f.Encode()

	// 长度前缀 = 9 + body
	if got, want := int(buf[0])<<8|int(buf[1]), global.HeaderSize+len(f.Body); got != want {
		t.Fatalf("长度前缀 %d，期望 %d", got, want)
	}
	got, rest, st := Next(buf)
	if st != FrameOK {
		t.Fatalf("状态 %v", st)
	}
	if len(rest) != 0 {
		t.Fatalf("剩余字节应为 0，实际 %d", len(rest))
	}
	if got.Seq != f.Seq || got.Type != f.Type || got.Ack != f.Ack {
		t.Fatalf("头部不一致: %+v", got)
	}
	if !bytes.Equal(got.Body, f.Body) {
		t.Fatalf("body 不一致: %x", got.Body)
	}
}

func TestNextPartial(t *testing.T) {
	f := Frame{Seq: 1, Type: global.TypeUnreliable, Body: bytes.Repeat([]byte{0xab}, 32)}
	buf := f.Encode()

	// 逐字节喂入，只有在完整时才返回 FrameOK
	for i := 0; i < len(buf)-1; i++ {
		if _, _, st := Next(buf[:i]); st != NeedMore {
			t.Fatalf("前缀长度 %d 应为 NeedMore，实际 %v", i, st)
		}
	}
	if _, _, st := Next(buf); st != FrameOK {
		t.Fatal("完整帧应返回 FrameOK")
	}
}

func TestNextCorrupt(t *testing.T) {
	buf := []byte{0x00, 0x03, 0x00, 0x00} // len=3 < 9
	if _, _, st := Next(buf); st != Corrupt {
		t.Fatalf("应判定 Corrupt，实际 %v", st)
	}
}

func TestTLVRoundTrip(t *testing.T) {
	w := NewWriter(64)
	w.Body(0x00, 2309)
	w.U16LE(7)
	w.String("BL_258494524")
	w.Blob([]byte{1, 2, 3, 4})

	buf := w.Bytes()
	kind, id, err := BodyPrefix(buf)
	if err != nil || kind != 0 || id != 2309 {
		t.Fatalf("前缀解析失败: %v %d %d", err, kind, id)
	}

	r := NewReader(buf[global.BodyPrefix:])
	if v, err := r.U16LE(); err != nil || v != 7 {
		t.Fatalf("u16 读取失败: %v %d", err, v)
	}
	if s, err := r.String(); err != nil || s != "BL_258494524" {
		t.Fatalf("字符串读取失败: %v %q", err, s)
	}
	if b, err := r.Blob(); err != nil || !bytes.Equal(b, []byte{1, 2, 3, 4}) {
		t.Fatalf("blob 读取失败: %v %x", err, b)
	}
	if r.Remaining() != 0 {
		t.Fatalf("应读完，剩余 %d", r.Remaining())
	}
}

func TestReaderShort(t *testing.T) {
	r := NewReader([]byte{1, 2})
	if _, err := r.U32LE(); err == nil {
		t.Fatal("数据不足时应报错")
	}
	if _, err := NewReader([]byte{0xff, 0xff, 0xff, 0xff}).Blob(); err == nil {
		t.Fatal("长度越界时应报错")
	}
}
