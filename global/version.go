package global

// 构建信息，可在编译期注入：
//
//	go build -ldflags "-X mouding/global.Version=1.2.3 -X mouding/global.Commit=abc123"
var (
	Version = "0.1.0"
	Commit  = "dev"
	BuildAt = "unknown"
)
