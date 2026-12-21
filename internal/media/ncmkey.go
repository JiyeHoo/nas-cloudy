// Adapted from Cloudy internal/local (AGPL-3.0).
package media

import (
	"bytes"
	"crypto/aes"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
)

// neteaseKeyMark starts what NetEase's own app writes into the comment of a
// song it downloads: its details, the song's ID among them, enciphered.
const neteaseKeyMark = "163 key(Don't modify):"

// neteaseKeyCipher is the key those details are enciphered with (AES-128,
// ECB), the same in every copy of NetEase's app.
var neteaseKeyCipher = []byte(`#14ljk_!\]&0U<'(`)

// neteaseKeyID is the NetEase song a comment of NetEase's own app says the
// file is, or 0: a song downloaded with it, put in the download folder or a
// local music folder, then plays from the file where the song is played
// (#84).
func neteaseKeyID(comment string) int64 {
	i := strings.Index(comment, neteaseKeyMark)
	if i < 0 {
		return 0
	}
	rest := comment[i+len(neteaseKeyMark):]
	end := strings.IndexFunc(rest, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '/' || r == '=')
	})
	if end >= 0 {
		rest = rest[:end]
	}
	sealed, err := base64.StdEncoding.DecodeString(rest)
	if err != nil || len(sealed) == 0 || len(sealed)%aes.BlockSize != 0 {
		return 0
	}
	block, err := aes.NewCipher(neteaseKeyCipher)
	if err != nil {
		return 0
	}
	plain := make([]byte, len(sealed))
	for off := 0; off < len(sealed); off += aes.BlockSize {
		block.Decrypt(plain[off:off+aes.BlockSize], sealed[off:off+aes.BlockSize])
	}
	if pad := int(plain[len(plain)-1]); pad >= 1 && pad <= aes.BlockSize && pad <= len(plain) {
		plain = plain[:len(plain)-pad]
	}
	// "music:{…}" for a song; "dj:{…}" for a podcast's episode, its song
	// under mainMusic.
	kind, body, ok := bytes.Cut(plain, []byte(":"))
	if !ok {
		return 0
	}
	var meta struct {
		MusicID   json.Number `json:"musicId"`
		MainMusic struct {
			ID json.Number `json:"id"`
		} `json:"mainMusic"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if dec.Decode(&meta) != nil {
		return 0
	}
	id := meta.MusicID
	if string(kind) == "dj" && meta.MainMusic.ID != "" {
		id = meta.MainMusic.ID
	}
	n, _ := strconv.ParseInt(string(id), 10, 64)
	return max(n, 0)
}
