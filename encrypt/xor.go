package encrypt

// xorCipher 是纯 Go 的 8 字节循环异或实现。
//
// 它是 C++ 后端的等价参考实现，也是 cgo 不可用时的回退路径。
type xorCipher struct {
	key [KeySize]byte
}

// NewXOR 返回纯 Go 实现。
func NewXOR(key [8]byte) Cipher { return &xorCipher{key: key} }

func (c *xorCipher) Key() [8]byte { return c.key }
func (c *xorCipher) Impl() string { return "go" }

// XORInPlace 原地异或。按 8 字节一组展开，尾部逐字节处理。
func (c *xorCipher) XORInPlace(b []byte) {
	k := c.key
	i := 0
	for ; i+KeySize <= len(b); i += KeySize {
		b[i] ^= k[0]
		b[i+1] ^= k[1]
		b[i+2] ^= k[2]
		b[i+3] ^= k[3]
		b[i+4] ^= k[4]
		b[i+5] ^= k[5]
		b[i+6] ^= k[6]
		b[i+7] ^= k[7]
	}
	for j := 0; i < len(b); i, j = i+1, j+1 {
		b[i] ^= k[j]
	}
}

func (c *xorCipher) Encrypt(dst, src []byte) int {
	n := copy(dst, src)
	c.XORInPlace(dst[:n])
	return n
}

func (c *xorCipher) Decrypt(dst, src []byte) int { return c.Encrypt(dst, src) }
