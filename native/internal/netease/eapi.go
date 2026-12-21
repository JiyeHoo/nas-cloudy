package netease

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// NetEase's desktop client calls the "eapi": its requests are encrypted and
// say which client and device sent them. The login refuses requests that do
// not look like the client's, so the login goes through it, as the
// NeteaseCloudMusicApi project's does.

const (
	eapiDomain = "https://interfacepc.music.163.com"
	eapiKey    = "e82ckenh8dichen8"
)

// The desktop client this app speaks as.
var eapiClient = map[string]string{
	"os":      "pc",
	"appver":  "3.1.17.204416",
	"osver":   "Microsoft-Windows-10-Professional-build-19045-64bit",
	"channel": "netease",
}

// eapiUA is that client's user agent. It has to be the client the header
// names: with the iPhone app's and a Windows header NetEase takes a request
// for forged, and refuses songs' addresses with -460, 检测到您的网络环境存在风险.
var eapiUA = "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Safari/537.36 Chrome/91.0.4472.164 NeteaseMusicDesktop/" + eapiClient["appver"]

var (
	deviceOnce sync.Once
	deviceID   string
)

// device returns this install's device ID, made once and kept in the user
// data directory: NetEase trusts a device it has seen before. It is no
// secret, so it stays out of the keychain, which asks the user before a
// rebuilt app reads it.
func device() string {
	deviceOnce.Do(func() {
		path := ""
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			path = filepath.Join(dir, "device-id")
			if b, err := os.ReadFile(path); err == nil && len(b) == 52 {
				deviceID = string(b)
				return
			}
		}
		const hexChars = "0123456789ABCDEF"
		b := make([]byte, 52)
		for i := range b {
			n, _ := rand.Int(rand.Reader, big.NewInt(16))
			b[i] = hexChars[n.Int64()]
		}
		deviceID = string(b)
		if path != "" {
			os.MkdirAll(filepath.Dir(path), 0o700)
			os.WriteFile(path, b, 0o600)
		}
	})
	return deviceID
}

// eapiPost calls path (as "/api/login/qrcode/unikey") through the eapi with
// data, and decodes the JSON it answers into out. The cookies it sets, the
// session's among them, go in the jar.
func eapiPost(path string, data map[string]any, out any) error {
	return eapiPostContext(context.Background(), path, data, out)
}

func eapiPostContext(ctx context.Context, path string, data map[string]any, out any) error {
	return eapiSend(ctx, eapiAs{}, path, data, out)
}

// eapiAs says how an eapi request goes when not as the app's usual client:
// to another host, speaking as another client, with another user agent.
// Unset fields keep the usual ones.
type eapiAs struct {
	domain  string
	client  map[string]string
	ua      string
	cookies []*http.Cookie // the session to send, if not the jar's
}

func eapiSend(ctx context.Context, as eapiAs, path string, data map[string]any, out any) error {
	if nas != nil {
		return nas.call(ctx, "eapi", path, nil, data, 0, out, false)
	}
	client := eapiClient
	if as.client != nil {
		client = as.client
	}
	cookies := as.cookies
	if cookies == nil {
		cookies = httpClient.Jar.Cookies(siteURL)
	}
	header := eapiHeader(client, device(), cookies, time.Now())
	data["header"] = header
	data["e_r"] = false
	params, err := eapiEncrypt(path, data)
	if err != nil {
		return err
	}
	domain, ua := eapiDomain, eapiUA
	if as.domain != "" {
		domain = as.domain
	}
	if as.ua != "" {
		ua = as.ua
	}
	req, err := http.NewRequestWithContext(ctx, "POST", domain+"/eapi/"+strings.TrimPrefix(path, "/api/"),
		strings.NewReader(url.Values{"params": {params}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Cookie", eapiCookie(header))
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// Sent by hand: the jar would add the site's cookies to these.
	start := time.Now()
	res, err := (&http.Client{Timeout: httpClient.Timeout}).Do(req)
	if err != nil {
		diagReply("EAPI", path, start, nil, nil, err)
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	var status apiError
	switch {
	case err != nil:
		diagReply("EAPI", path, start, nil, nil, err)
	case json.Unmarshal(body, &status) != nil:
		diagReply("EAPI", path, start, res, nil, fmt.Errorf("http %d, not JSON: %q", res.StatusCode, diagPrefix(body)))
	default:
		diagReply("EAPI", path, start, res, &status, nil)
	}
	// Keep what it sets for the site, whichever host set it: not for a
	// session of its own, which may no longer be the one signed in.
	if set := res.Cookies(); len(set) > 0 && as.cookies == nil {
		session := false
		for _, c := range set {
			c.Domain = ""
			c.Path = "/"
			session = session || c.Name == "MUSIC_U"
		}
		httpClient.Jar.SetCookies(siteURL, set)
		if session {
			diagf("session now %s", diagSession())
		}
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// eapiHeader is shared with private messaging, whose cookies belong to a
// captured account. It never reads a global jar or the device file itself.
func eapiHeader(client map[string]string, deviceID string, cookies []*http.Cookie, now time.Time) map[string]string {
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

func eapiCookie(header map[string]string) string {
	var cookie []string
	for k, v := range header {
		cookie = append(cookie, url.QueryEscape(k)+"="+url.QueryEscape(v))
	}
	return strings.Join(cookie, "; ")
}

// eapiOK calls path through the eapi with data, and fails unless NetEase
// answers code 200.
func eapiOK(path string, data map[string]any) error {
	var res apiError
	if err := eapiPost(path, data, &res); err != nil {
		return err
	}
	if res.Code != 200 {
		msg := res.Message
		if msg == "" {
			msg = res.Msg
		}
		return fmt.Errorf("netease: %s: code %d %s", path, res.Code, msg)
	}
	return nil
}

// eapiEncrypt seals a request as the client does: the path, the JSON and
// their digest, in AES-128-ECB, in hex.
func eapiEncrypt(path string, data any) (string, error) {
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
