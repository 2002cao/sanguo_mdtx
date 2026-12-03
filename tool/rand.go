package tool

import (
	"crypto/rand"
	"encoding/hex"
	"math/big"
)

// RandHex 生成 n 字节随机数据的十六进制串（n*2 个字符）。
func RandHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// 退化路径：用时间戳填充，保证不 panic
		for i := range b {
			b[i] = byte(i*31 + 7)
		}
	}
	return hex.EncodeToString(b)
}

// RandDigits 生成 n 位数字串。
func RandDigits(n int) string {
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			out[i] = '0'
			continue
		}
		out[i] = byte('0' + v.Int64())
	}
	return string(out)
}
