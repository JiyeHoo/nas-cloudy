// Package provider sends only the Cloudy operations served by NetEase.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrUnauthorized = errors.New("网易云音乐登录已失效")

const Site = "https://music.163.com"
const ua = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15"
const desktopUA = "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Safari/537.36 Chrome/91.0.4472.164 NeteaseMusicDesktop/3.1.17.204416"

var desktop = map[string]string{"os": "pc", "appver": "3.1.17.204416", "osver": "Microsoft-Windows-10-Professional-build-19045-64bit", "channel": "netease"}

type Request struct {
	Mode    string         `json:"mode"`
	Path    string         `json:"path"`
	Query   url.Values     `json:"query,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
	Account int64          `json:"account,omitempty"`
}

var client = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}

func Call(ctx context.Context, op Request, cookies []*http.Cookie, device string) (json.RawMessage, []*http.Cookie, error) {
	if !Allowed(op.Path) && op.Path != "/api/song/enhance/download/url/v1" {
		return nil, nil, errors.New("不支持此网易云操作")
	}
	endpoint := Site + op.Path
	method, agent := http.MethodGet, ua
	var body io.Reader
	var headerCookie string
	switch op.Mode {
	case "get":
		if len(op.Query) > 0 {
			endpoint += "?" + op.Query.Encode()
		}
	case "post":
		method = "POST"
		body = strings.NewReader(op.Query.Encode())
	case "eapi":
		method = "POST"
		agent = desktopUA
		profile, domain := desktop, "https://interfacepc.music.163.com"
		// Cloudy reports plays through the macOS client log service.
		if op.Path == "/api/feedback/weblog" {
			profile = map[string]string{"os": "osx", "appver": "3.1.10.5100", "osver": "15.5", "channel": "netease"}
			domain = "https://clientlog.music.163.com"
			agent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) NeteaseMusicDesktop/3.1.10.5100"
		}
		header := Header(profile, device, cookies, time.Now())
		headerCookie = HeaderCookie(header)
		if op.Data == nil {
			op.Data = map[string]any{}
		}
		op.Data["header"] = header
		op.Data["e_r"] = false
		sealed, err := Seal(op.Path, op.Data)
		if err != nil {
			return nil, nil, err
		}
		endpoint = domain + "/eapi/" + strings.TrimPrefix(op.Path, "/api/")
		body = strings.NewReader(url.Values{"params": {sealed}}.Encode())
	case "weapi":
		method = "POST"
		csrf := ""
		for _, c := range cookies {
			if c.Name == "__csrf" {
				csrf = c.Value
			}
		}
		if op.Data == nil {
			op.Data = map[string]any{}
		}
		op.Data["csrf_token"] = csrf
		form, err := WebForm(op.Data)
		if err != nil {
			return nil, nil, err
		}
		endpoint = Site + "/weapi/" + strings.TrimPrefix(op.Path, "/api/") + "?" + url.Values{"csrf_token": {csrf}}.Encode()
		body = strings.NewReader(form.Encode())
	default:
		return nil, nil, errors.New("请求方式无效")
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Referer", Site+"/")
	if method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", Site)
	}
	if headerCookie != "" {
		req.Header.Set("Cookie", headerCookie)
	} else {
		for _, c := range cookies {
			req.AddCookie(c)
		}
	}
	reply, err := client.Do(req)
	if err != nil {
		return nil, nil, errors.New("无法连接网易云音乐")
	}
	defer reply.Body.Close()
	if reply.StatusCode == http.StatusUnauthorized {
		return nil, nil, ErrUnauthorized
	}
	if reply.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("网易云音乐响应 HTTP %d", reply.StatusCode)
	}
	const limit = 20 << 20
	raw, err := io.ReadAll(io.LimitReader(reply.Body, limit+1))
	if err != nil || len(raw) > limit || !json.Valid(raw) {
		return nil, nil, errors.New("网易云音乐响应格式异常")
	}
	set := reply.Cookies()
	if op.Path == "/api/login/qrcode/client/login" {
		return qrReply(raw, set)
	}
	return bytes.TrimSpace(raw), set, nil
}

// Some client versions return their login cookie in the QR response body.
// Keep it server-side and forward only the status and display information.
func qrReply(raw json.RawMessage, set []*http.Cookie) (json.RawMessage, []*http.Cookie, error) {
	var qr struct {
		Code      int    `json:"code"`
		Message   string `json:"message"`
		Nickname  string `json:"nickname"`
		AvatarURL string `json:"avatarUrl"`
		Cookie    string `json:"cookie,omitempty"`
	}
	if err := json.Unmarshal(raw, &qr); err != nil {
		return nil, nil, err
	}
	if qr.Code == 803 && qr.Cookie != "" {
		// Header cookies take precedence when NetEase supplies both formats.
		bodyCookies := make([]*http.Cookie, 0, 3)
		for part := range strings.SplitSeq(qr.Cookie, ";") {
			values, err := http.ParseCookie(strings.TrimSpace(part))
			if err != nil || len(values) != 1 {
				continue
			}
			c := values[0]
			switch c.Name {
			case "MUSIC_U", "__csrf", "NMTID":
				bodyCookies = append(bodyCookies, c)
			}
		}
		set = append(bodyCookies, set...)
	}
	qr.Cookie = ""
	display, err := json.Marshal(qr)
	return display, set, err
}
