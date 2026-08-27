package ingest

import (
	"crypto/rand"
	"encoding/hex"
)

// randHex 生成短随机十六进制串，用于实体 ID。
func randHex() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
