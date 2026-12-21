package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var rangeHeader = regexp.MustCompile(`^bytes=([0-9]+-[0-9]*|-[0-9]+)$`)

func mediaURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 8192 || u.Opaque != "" || u.User != nil || u.Port() != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("媒体链接无效")
	}
	h := strings.ToLower(u.Hostname())
	if !strings.HasSuffix(h, ".music.126.net") && !strings.HasSuffix(h, ".music.163.com") && !strings.HasSuffix(h, ".music.127.net") {
		return nil, errors.New("媒体地址不属于网易云 CDN")
	}
	// The API itself is outside the media allowlist.
	if h == "interface.music.163.com" || h == "interfacepc.music.163.com" {
		return nil, errors.New("无效媒体地址")
	}
	u.Scheme = "https"
	return u, nil
}

var resourceClient = &http.Client{
	Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}).DialContext, ResponseHeaderTimeout: 15 * time.Second, TLSHandshakeTimeout: 7 * time.Second, IdleConnTimeout: 60 * time.Second},
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 {
			return errors.New("媒体重定向过多")
		}
		u, err := mediaURL(r.URL.String())
		if err != nil {
			return err
		}
		r.URL = u
		return nil
	},
}

func getResource(ctx context.Context, raw, method, byteRange string) (*http.Response, error) {
	u, err := mediaURL(raw)
	if err != nil {
		return nil, err
	}
	if method != "GET" && method != "HEAD" {
		return nil, errors.New("媒体请求方式无效")
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if err != nil {
		return nil, err
	}
	if byteRange != "" {
		if !rangeHeader.MatchString(byteRange) {
			return nil, errors.New("媒体分段范围无效")
		}
		req.Header.Set("Range", byteRange)
	}
	req.Header.Set("Referer", "https://music.163.com/")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := resourceClient.Do(req)
	if err != nil {
		return nil, errors.New("无法连接网易云媒体服务器")
	}
	return resp, nil
}
