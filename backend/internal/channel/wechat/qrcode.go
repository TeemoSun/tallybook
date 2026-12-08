package wechat

import (
	"github.com/skip2/go-qrcode"
)

// qrPNG 把二维码内容渲染为 PNG（供网页展示）。
func qrPNG(content string) ([]byte, error) {
	return qrcode.Encode(content, qrcode.Medium, 320)
}
