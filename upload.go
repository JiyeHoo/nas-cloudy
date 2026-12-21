package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"nas-cloudy/internal/provider"
)

const uploadBucket = "jd-musicrep-privatecloud-audio-public"

type uploadTicket struct {
	owner, key, token, md5 string
	expires                time.Time
}

var uploadMD5 = regexp.MustCompile(`^[a-f0-9]{32}$`)

// Keep the provider-issued NOS bearer and object key together in the gateway.
// The browser receives a short-lived ticket bound to its authenticated session.
func (a *MusicAPI) allocateUpload(w http.ResponseWriter, r *http.Request, s credential, op provider.Request) {
	if s.Values["MUSIC_U"] == "" {
		musicError(w, 401, "请先登录网易云音乐")
		return
	}
	name, _ := op.Data["filename"].(string)
	ext, _ := op.Data["ext"].(string)
	md5, _ := op.Data["md5"].(string)
	if name == "" || len(name) > 1024 || !uploadMD5.MatchString(md5) || !slices.Contains([]string{"mp3", "flac", "m4a", "ogg", "wav", "ape", "aac", "wma"}, ext) {
		musicError(w, 400, "上传文件参数无效")
		return
	}
	op.Mode = "eapi"
	op.Query = nil
	op.Data = map[string]any{"bucket": uploadBucket, "filename": name, "ext": ext, "md5": md5, "local": false, "nos_product": 3, "type": "audio"}
	raw, err := a.callSession(r, op, s)
	if err != nil {
		musicError(w, 502, err.Error())
		return
	}
	var allocation struct {
		Code   int `json:"code"`
		Result struct {
			Key   string `json:"objectKey"`
			Token string `json:"token"`
			ID    int64  `json:"resourceId"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &allocation) != nil {
		musicError(w, 502, "网易云未返回云盘上传对象")
		return
	}
	if allocation.Code != 200 {
		musicJSON(w, 200, map[string]int{"code": allocation.Code})
		return
	}
	result := allocation.Result
	if result.Token == "" || result.Key == "" || strings.ContainsAny(result.Key, "?#\\") || strings.Contains(result.Key, "..") || strings.HasPrefix(result.Key, "/") {
		musicError(w, 502, "网易云返回了无效的上传对象")
		return
	}
	token := randomToken()
	now := time.Now()
	a.mu.Lock()
	for id, t := range a.uploads {
		if now.After(t.expires) {
			delete(a.uploads, id)
		}
	}
	if len(a.uploads) >= 256 {
		a.mu.Unlock()
		musicError(w, 429, "正在上传的文件较多，请稍后重试")
		return
	}
	a.uploads[token] = uploadTicket{s.Generation, result.Key, result.Token, md5, now.Add(10 * time.Minute)}
	a.mu.Unlock()
	allocation.Result.Token = token
	musicJSON(w, 200, allocation)
}

var nosClient = &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}

func (a *MusicAPI) uploadContent(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("X-Cloudy-Upload")
	s := a.requestAccount(r)
	owner := s.Generation
	a.mu.Lock()
	t, ok := a.uploads[key]
	if ok && owner != "" && t.owner == owner {
		delete(a.uploads, key)
	} else {
		ok = false
	}
	a.mu.Unlock()
	if s.Values["MUSIC_U"] == "" || !ok || time.Now().After(t.expires) {
		musicError(w, 403, "云盘上传授权已过期")
		return
	}
	const limit = 128 << 20
	if r.ContentLength <= 0 || r.ContentLength > limit {
		musicError(w, 413, "文件超过浏览器云盘上传限制，或长度无效")
		return
	}
	parts := strings.Split(t.key, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	object := parts[0]
	if len(parts) > 1 {
		object += "%2F" + strings.Join(parts[1:], "/")
	}
	// NetEase's LBS entry for this fixed bucket returns nosup-jd1.127.net.
	endpoint := "https://nosup-jd1.127.net/" + uploadBucket + "/" + object + "?offset=0&complete=true&version=1.0"
	req, err := http.NewRequestWithContext(r.Context(), "POST", endpoint, http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		musicError(w, 400, "无法打开上传数据")
		return
	}
	req.ContentLength = r.ContentLength
	req.Header.Set("Content-Type", "audio/mpeg")
	req.Header.Set("x-nos-token", t.token)
	req.Header.Set("Content-MD5", t.md5)
	resp, err := nosClient.Do(req)
	if err != nil {
		musicError(w, 502, "无法连接网易云文件服务")
		return
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 2048))
	if resp.StatusCode != 200 {
		musicError(w, 502, "网易云文件服务未接受此次上传")
		return
	}
	musicJSON(w, 200, map[string]bool{"ok": true})
}
