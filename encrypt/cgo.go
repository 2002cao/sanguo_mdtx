//go:build cgo

package encrypt

/*
#cgo CXXFLAGS: -std=c++17 -O2 -I${SRCDIR}
#cgo LDFLAGS: -lstdc++
#include <stdint.h>
#include "decrypt_cpp.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

// cppCipher 通过 cgo 调用 C++ 实现。
type cppCipher struct {
	key [KeySize]byte
}

// newNative 在 cgo 可用时返回 C++ 后端。
func newNative(key [8]byte) (Cipher, error) {
	return &cppCipher{key: key}, nil
}

func (c *cppCipher) Key() [8]byte { return c.key }
func (c *cppCipher) Impl() string { return "cpp" }

func (c *cppCipher) XORInPlace(b []byte) {
	if len(b) == 0 {
		return
	}
	C.mdtx_xor_stream(
		(*C.uint8_t)(unsafe.Pointer(&c.key[0])),
		(*C.uint8_t)(unsafe.Pointer(&b[0])),
		C.int(len(b)),
		(*C.uint8_t)(unsafe.Pointer(&b[0])),
	)
}

func (c *cppCipher) Encrypt(dst, src []byte) int {
	n := copy(dst, src)
	c.XORInPlace(dst[:n])
	return n
}

func (c *cppCipher) Decrypt(dst, src []byte) int { return c.Encrypt(dst, src) }

// DeriveKeyNative 用 C++ 实现推导密钥，主要用于交叉验证。
func DeriveKeyNative(v1, v2 []byte) ([8]byte, error) {
	var out [8]byte
	if len(v1) != KeySize || len(v2) != KeySize {
		return out, ErrKeySize
	}
	rc := C.mdtx_derive_key(
		(*C.uint8_t)(unsafe.Pointer(&v1[0])),
		(*C.uint8_t)(unsafe.Pointer(&v2[0])),
		(*C.uint8_t)(unsafe.Pointer(&out[0])),
	)
	if rc != 0 {
		return out, errors.New("encrypt: cpp derive key failed")
	}
	return out, nil
}
