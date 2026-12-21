// Adapted from nya-owo/cloudy 91f5681 (AGPL-3.0).
package provider

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func Header(client map[string]string, deviceID string, cookies []*http.Cookie, now time.Time) map[string]string {
	header := map[string]string{
		"osver":       client["osver"],
		"deviceId":    deviceID,
		"os":          client["os"],
		"appver":      client["appver"],
		"versioncode": "140",
		"mobilename":  "",
		"buildver":    fmt.Sprint(now.Unix()),
		"resolution":  "1920x1080",
		"channel":     client["channel"],
		"requestId":   fmt.Sprintf("%d_%04d", now.UnixMilli(), now.Nanosecond()%1000),
		"__csrf":      "",
	}
	for _, c := range cookies {
		switch c.Name {
		case "MUSIC_U", "NMTID":
			header[c.Name] = c.Value
		case "__csrf":
			header["__csrf"] = c.Value
		}
	}
	return header
}

func HeaderCookie(header map[string]string) string {
	var cookie []string
	for k, v := range header {
		cookie = append(cookie, url.QueryEscape(k)+"="+url.QueryEscape(v))
	}
	return strings.Join(cookie, "; ")
}

func Seal(path string, data any) (string, error) {
	text, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	digest := md5.Sum([]byte("nobody" + path + "use" + string(text) + "md5forencrypt"))
	plain := []byte(path + "-36cd479b6b5-" + string(text) + "-36cd479b6b5-" + hex.EncodeToString(digest[:]))
	block, err := aes.NewCipher([]byte(eapiKey))
	if err != nil {
		return "", err
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	plain = append(plain, bytes.Repeat([]byte{byte(pad)}, pad)...)
	out := make([]byte, len(plain))
	for i := 0; i < len(plain); i += aes.BlockSize {
		block.Encrypt(out[i:i+aes.BlockSize], plain[i:i+aes.BlockSize])
	}
	return strings.ToUpper(hex.EncodeToString(out)), nil
}
func WebForm(data map[string]any) (url.Values, error) {
	plain, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	key := make([]byte, 16)
	for i := range key {
		n, err := rand.Int(rand.Reader, big.NewInt(62))
		if err != nil {
			return nil, err
		}
		key[i] = alphabet[n.Int64()]
	}
	return privateWEAPIKey(plain, key)
}

func privateWEAPIKey(plain, key []byte) (url.Values, error) {
	encrypt := func(text, key []byte) (string, error) {
		block, err := aes.NewCipher(key)
		if err != nil {
			return "", err
		}
		pad := aes.BlockSize - len(text)%aes.BlockSize
		padded := append(append([]byte(nil), text...), make([]byte, pad)...)
		for i := len(text); i < len(padded); i++ {
			padded[i] = byte(pad)
		}
		cipher.NewCBCEncrypter(block, []byte("0102030405060708")).CryptBlocks(padded, padded)
		return base64.StdEncoding.EncodeToString(padded), nil
	}
	first, err := encrypt(plain, []byte("0CoJUm6Qyw8W8jud"))
	if err != nil {
		return nil, err
	}
	params, err := encrypt([]byte(first), key)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode([]byte(privateWEAPIPublicKey))
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	rsaKey := pub.(*rsa.PublicKey)
	reversed := append([]byte(nil), key...)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	n := new(big.Int).Exp(new(big.Int).SetBytes(reversed), big.NewInt(int64(rsaKey.E)), rsaKey.N)
	return url.Values{"params": {params}, "encSecKey": {fmt.Sprintf("%0256x", n)}}, nil
}

const privateWEAPIPublicKey = `-----BEGIN PUBLIC KEY-----
MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDgtQn2JZ34ZC28NWYpAUd98iZ37BUrX/aKzmFbt7clFSs6sXqHauqKWqdtLkF2KexO40H1YTX8z2lSgBBOAxLsvaklV8k4cBFK9snQXE9/DDaFt6Rr7iVZMldczhC0JNgTz+SHXT6CBHuX3e9SdB1Ua44oncaTWz7OBGLbCiK45wIDAQAB
-----END PUBLIC KEY-----`

const eapiKey = "e82ckenh8dichen8"
