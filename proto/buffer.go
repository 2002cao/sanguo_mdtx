package proto

// Buffer 是连接级的读缓冲：负责拼接、切帧、压缩已消费部分。
type Buffer struct {
	buf []byte
	off int
}

// NewBuffer 创建读缓冲。
func NewBuffer(capHint int) *Buffer {
	return &Buffer{buf: make([]byte, 0, capHint)}
}

// Append 追加新读到的字节。
func (b *Buffer) Append(p []byte) {
	// 已消费过半时先压缩，避免无限增长
	if b.off > 0 && b.off >= len(b.buf)/2 && b.off >= 4096 {
		n := copy(b.buf, b.buf[b.off:])
		b.buf = b.buf[:n]
		b.off = 0
	}
	b.buf = append(b.buf, p...)
}

// Len 返回未消费字节数。
func (b *Buffer) Len() int { return len(b.buf) - b.off }

// Next 从缓冲里切出一帧。
func (b *Buffer) Next() (Frame, ParseStatus) {
	f, rest, st := Next(b.buf[b.off:])
	switch st {
	case FrameOK:
		// 计算已消费长度
		consumed := len(b.buf) - b.off - len(rest)
		b.off += consumed
	case Corrupt:
		// 错位：整段丢弃，由上层重连
		b.buf = b.buf[:0]
		b.off = 0
	}
	return f, st
}

// Reset 清空缓冲。
func (b *Buffer) Reset() {
	b.buf = b.buf[:0]
	b.off = 0
}
