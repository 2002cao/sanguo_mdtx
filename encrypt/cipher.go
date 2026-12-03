// Package encrypt 负责报文体混淆层的加解密。
//
// 协议事实（来自抓包逆向）：
//   - 每个方向的「首帧」是明文（握手），之后所有 body 用同一份 8 字节密钥循环异或；
//   - 密钥不是硬编码：服务端在明文握手里下发 V1、V2，key = V1 XOR V2；
//   - 因此这里把它叫「混淆」而不是「加密」。
//
// 本包提供两种后端：
//   - C++（cgo 编译 decrypt_cpp.cpp，需要 g++/clang，构建标签 cgo）
//   - 纯 Go 回退（默认，零依赖）
//
// 通过 New() 自动选择；可用 Backend() 查询当前生效的后端。
package encrypt

import (
	"errors"
	"fmt"
)

// KeySize 是循环密钥的长度。
const KeySize = 8

// ErrKeySize 表示密钥长度不合法。
var ErrKeySize = errors.New("encrypt: key must be 8 bytes")

// Cipher 是报文体混淆接口。XOR 是对称的，Encrypt/Decrypt 等价。
type Cipher interface {
	// XORInPlace 原地异或整个缓冲区。
	XORInPlace(b []byte)
	// Encrypt 将 src 异或到 dst，返回写入字节数。
	Encrypt(dst, src []byte) int
	// Decrypt 与 Encrypt 等价（XOR 对称）。
	Decrypt(dst, src []byte) int
	// Key 返回密钥副本。
	Key() [8]byte
	// Impl 返回后端名称："cpp" 或 "go"。
	Impl() string
}

// DeriveKey 按协议规则计算密钥：key = v1 XOR v2。
func DeriveKey(v1, v2 []byte) ([8]byte, error) {
	var k [8]byte
	if len(v1) != KeySize || len(v2) != KeySize {
		return k, fmt.Errorf("%w: got v1=%d v2=%d", ErrKeySize, len(v1), len(v2))
	}
	for i := 0; i < KeySize; i++ {
		k[i] = v1[i] ^ v2[i]
	}
	return k, nil
}

// New 创建加解密器：优先 C++ 后端，不可用时自动回退纯 Go。
func New(key [8]byte) Cipher {
	if c, err := newNative(key); err == nil {
		return c
	}
	return NewXOR(key)
}

// Backend 返回默认后端名称。
func Backend() string {
	if _, err := newNative([8]byte{}); err == nil {
		return "cpp"
	}
	return "go"
}
