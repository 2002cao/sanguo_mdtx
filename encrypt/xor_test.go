package encrypt

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// 真实抓包里的握手值与最终密钥（登录.pcapng / S2C#0）。
var (
	realV1, _ = hex.DecodeString("4d37e05e7f5e0900")
	realV2, _ = hex.DecodeString("1ba1d75426cb0800")
	realKey   = "5696370a59950100"
)

func TestDeriveKeyFromCapture(t *testing.T) {
	k, err := DeriveKey(realV1, realV2)
	if err != nil {
		t.Fatalf("DeriveKey: %v", err)
	}
	if got := hex.EncodeToString(k[:]); got != realKey {
		t.Fatalf("密钥不符: got %s want %s", got, realKey)
	}
}

func TestDeriveKeyBadLength(t *testing.T) {
	if _, err := DeriveKey(realV1[:7], realV2); err == nil {
		t.Fatal("长度非法时应返回错误")
	}
}

func TestXORRoundTrip(t *testing.T) {
	k, _ := DeriveKey(realV1, realV2)
	c := NewXOR(k)

	plain := []byte("hello mouding 谋定天下 0123456789")
	buf := append([]byte(nil), plain...)
	c.XORInPlace(buf)
	if bytes.Equal(buf, plain) {
		t.Fatal("异或后不应与原值相同")
	}
	c.XORInPlace(buf)
	if !bytes.Equal(buf, plain) {
		t.Fatalf("往返失败: %q", buf)
	}
}

// 用真实密文验证：登录请求帧体前 16 字节解密后应为 00 05 09 00 ...
func TestDecryptRealCiphertext(t *testing.T) {
	k, _ := DeriveKey(realV1, realV2)
	c := New(k)

	cipherText, _ := hex.DecodeString("56933e0a599501005696370a59950100")
	want, _ := hex.DecodeString("00050900000000000000000000000000")

	buf := append([]byte(nil), cipherText...)
	c.XORInPlace(buf)
	if !bytes.Equal(buf, want) {
		t.Fatalf("解密结果不符:\n got %x\nwant %x", buf, want)
	}
}

func TestNewFallsBack(t *testing.T) {
	k, _ := DeriveKey(realV1, realV2)
	c := New(k)
	if c.Impl() != "go" && c.Impl() != "cpp" {
		t.Fatalf("未知实现 %q", c.Impl())
	}
	if c.Key() != k {
		t.Fatal("Key() 返回值不一致")
	}
}

func BenchmarkXORInPlace(b *testing.B) {
	k, _ := DeriveKey(realV1, realV2)
	c := New(k)
	buf := make([]byte, 4096)
	b.SetBytes(int64(len(buf)))
	for i := 0; i < b.N; i++ {
		c.XORInPlace(buf)
	}
}
