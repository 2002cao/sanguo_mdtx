package gameproto

import (
	"mouding/global"
	"mouding/proto"
)

// DeviceReport 是设备指纹上报（msgid=1539），body 实测 402 字节。
//
// 各字段的名字是逆向推断的；布局严格按抓包复刻，
// 默认值取实测样本（LENOVO / Windows 11 26300 / AMD），可按需覆盖。
type DeviceReport struct {
	UID      string
	Ticket   string
	Session  []byte // 8 字节
	Finger   string // 40 hex，疑似 SHA1
	Platform string // "windows"
	Version  string // "1.39.0"
	Model    string // "82LN (LENOVO)"
	OS       string // "Windows 11  (10.0.26300) 64bit"
	DeviceID string // "C8154ED2543E"
	Token    string
	Channel  string // "1000005"
	Sub      string // "101"
	Flag     string // "0"
	GPU      string // "AMD Radeon(TM) Graphics"
	Memory   string // "6433994298266488832"
	Country  string // "CN"
	Stamp    uint32
}

// NewDeviceReport 返回带实测默认值的设备上报。
func NewDeviceReport(uid, token string) *DeviceReport {
	return &DeviceReport{
		UID:      uid,
		Session:  []byte{0xd1, 0xe2, 0x88, 0x60, 0x10, 0x00, 0x00, 0x00},
		Finger:   "ad34c4f3e1594ecf59bbdc86f185ea00a50d2dea",
		Platform: "windows",
		Version:  global.DefaultVersion,
		Model:    "82LN (LENOVO)",
		OS:       "Windows 11  (10.0.26300) 64bit",
		DeviceID: "C8154ED2543E",
		Token:    token,
		Channel:  global.DefaultChannel,
		Sub:      "101",
		Flag:     "0",
		GPU:      "AMD Radeon(TM) Graphics",
		Memory:   "6433994298266488832",
		Country:  global.DefaultCountry,
	}
}

// Encode 生成完整 body。
func (d *DeviceReport) Encode() []byte {
	w := proto.NewWriter(420)
	w.Body(0x00, global.MsgDeviceReport) // 00 03 06 00
	w.U32LE(0)
	w.U32LE(1)
	w.U32LE(0)
	w.String(d.UID)
	w.String(d.Ticket)
	if len(d.Session) == 8 {
		w.Blob(d.Session)
	} else {
		w.Blob([]byte{0xd1, 0xe2, 0x88, 0x60, 0x10, 0x00, 0x00, 0x00})
	}
	w.U32LE(298)
	w.U32LE(17)
	w.U32LE(2)
	w.U32LE(2018)
	for i := 0; i < 6; i++ { // 6 个空值
		w.U32LE(0)
	}
	w.String(d.Finger)
	w.String(d.Platform)
	w.String("")
	w.String(d.Version)
	w.String(d.Model)
	w.String(d.OS)
	w.String(d.DeviceID)
	w.String(d.Token)
	w.String(d.Channel)
	w.String(d.Sub)
	w.String(d.Flag)
	w.String(d.GPU)
	w.String(d.Memory)
	w.String(d.Platform)
	w.String(d.Country)
	if d.Stamp == 0 {
		d.Stamp = uint32(1795966079)
	}
	w.BlobU32LE(d.Stamp)
	return w.Bytes()
}
