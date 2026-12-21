package local

import (
	"crypto/aes"
	"encoding/base64"
	"testing"
)

// sealNeteaseKey writes details as NetEase's app does.
func sealNeteaseKey(plain string) string {
	b := []byte(plain)
	pad := aes.BlockSize - len(b)%aes.BlockSize
	for range pad {
		b = append(b, byte(pad))
	}
	block, _ := aes.NewCipher(neteaseKeyCipher)
	out := make([]byte, len(b))
	for off := 0; off < len(b); off += aes.BlockSize {
		block.Encrypt(out[off:off+aes.BlockSize], b[off:off+aes.BlockSize])
	}
	return neteaseKeyMark + base64.StdEncoding.EncodeToString(out)
}

// A file NetEase's own app downloaded says which song it is (#84).
func TestNeteaseKeyID(t *testing.T) {
	for comment, want := range map[string]int64{
		sealNeteaseKey(`music:{"musicId":186001,"musicName":"晴天","format":"flac"}`): 186001,
		sealNeteaseKey(`music:{"musicId":"1974443814"}`):                            1974443814,
		sealNeteaseKey(`dj:{"programId":1,"mainMusic":{"id":2087654321}}`):          2087654321,
		"before " + sealNeteaseKey(`music:{"musicId":5}`) + "\x00after":             5,
		"163 key(Don't modify):not base64!":                                         0,
		"a comment of the listener's":                                               0,
		sealNeteaseKey(`music:{"musicName":"no id"}`):                               0,
	} {
		if got := neteaseKeyID(comment); got != want {
			t.Errorf("%.40q: %d, want %d", comment, got, want)
		}
	}
}
