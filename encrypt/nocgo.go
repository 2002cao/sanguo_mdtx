//go:build !cgo

package encrypt

import "errors"

// ErrNoNative 表示当前构建未启用 cgo，C++ 后端不可用。
var ErrNoNative = errors.New("encrypt: C++ 后端不可用（需要 CGO_ENABLED=1 与 g++/clang）")

// newNative 在无 cgo 时总是失败，调用方会回退到纯 Go 实现。
func newNative(key [8]byte) (Cipher, error) {
	return nil, ErrNoNative
}

// DeriveKeyNative 在无 cgo 时返回错误。
func DeriveKeyNative(v1, v2 []byte) ([8]byte, error) {
	var out [8]byte
	return out, ErrNoNative
}
