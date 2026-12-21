package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"nas-cloudy/internal/provider"
)

const sessionCookie = "cloudy-account"
const challengeCookie = "cloudy-qr"
const revisionHeader = "X-Cloudy-Account-Version"
const accountPath = "/api/nuser/account/get"

var tokenFormat = regexp.MustCompile(`^[a-f0-9]{64}$`)

type cloudProfile struct {
	UserID   int64  `json:"userId"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatarUrl"`
}
type credential struct {
	Generation string            `json:"generation"`
	Profile    *cloudProfile     `json:"profile"`
	Values     map[string]string `json:"cookies"`
	Until      time.Time         `json:"until"`
	VerifiedAt time.Time         `json:"verifiedAt,omitempty"`
}

func (s credential) cookies() []*http.Cookie {
	var result []*http.Cookie
	for _, name := range []string{"MUSIC_U", "__csrf", "NMTID"} {
		if v := s.Values[name]; v != "" {
			result = append(result, &http.Cookie{Name: name, Value: v})
		}
	}
	return result
}
func (s *credential) accept(set []*http.Cookie) bool {
	changed := false
	if s.Values == nil {
		s.Values = map[string]string{}
	}
	for _, c := range set {
		if slices.Contains([]string{"MUSIC_U", "__csrf", "NMTID"}, c.Name) {
			value := c.Value
			if c.MaxAge < 0 || (!c.Expires.IsZero() && !c.Expires.After(time.Now())) {
				value = ""
			}
			if s.Values[c.Name] == value {
				continue
			}
			changed = true
			if value == "" {
				delete(s.Values, c.Name)
			} else {
				s.Values[c.Name] = value
			}
		}
	}
	return changed
}

type challenge struct {
	mu         sync.Mutex
	key        string
	session    credential
	generation string
	expires    time.Time
}
type MusicAPI struct {
	dir, path, device string
	sessions          sync.Mutex
	saved             credential
	callProvider      func(context.Context, provider.Request, []*http.Cookie, string) (json.RawMessage, []*http.Cookie, error)
	mu                sync.Mutex
	pending           map[string]*challenge
	uploads           map[string]uploadTicket
}

func randomToken() string {
	var buf [32]byte
	rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}
func NewMusicAPI(home, cookiePath string) (*MusicAPI, error) {
	dir := filepath.Join(home, "netease-sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	devfile := filepath.Join(dir, "device")
	dev, err := os.ReadFile(devfile)
	if errors.Is(err, os.ErrNotExist) {
		dev = []byte(strings.ToUpper(randomToken()[:52]))
		err = os.WriteFile(devfile, dev, 0600)
	}
	if err != nil {
		return nil, err
	}
	if len(dev) != 52 {
		return nil, errors.New("网易云设备配置损坏")
	}
	a := &MusicAPI{callProvider: provider.Call, dir: dir, path: cookiePath, device: string(dev), pending: map[string]*challenge{}, uploads: map[string]uploadTicket{}}
	return a, a.loadAccount()
}
func (a *MusicAPI) Mount(m *http.ServeMux) {
	m.HandleFunc("POST /api/provider", a.forCurrentAccount(a.provider))
	m.HandleFunc("GET /api/resource", a.resource)
	m.HandleFunc("POST /api/cloud/content", a.forCurrentAccount(a.uploadContent))
	m.HandleFunc("GET /api/session", a.status)
	m.HandleFunc("POST /api/logout", a.forCurrentAccount(a.logout))
	m.HandleFunc("POST /api/account/import", a.forCurrentAccount(a.importSession))
}
func musicJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func musicError(w http.ResponseWriter, code int, msg string) {
	musicJSON(w, code, map[string]string{"error": msg})
}
func namedToken(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil || !tokenFormat.MatchString(c.Value) {
		return ""
	}
	return c.Value
}
func (a *MusicAPI) cookie(w http.ResponseWriter, r *http.Request, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: a.path, MaxAge: age, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil})
}
func (a *MusicAPI) status(w http.ResponseWriter, r *http.Request) {
	s := a.current()
	musicJSON(w, 200, map[string]any{"signedIn": s.Values["MUSIC_U"] != "", "profile": s.Profile, "generation": s.Generation})
}
func (a *MusicAPI) logout(w http.ResponseWriter, r *http.Request) {
	s := a.requestAccount(r)
	if !a.replaceAccount(w, r, s.Generation, credential{}) {
		return
	}
	a.mu.Lock()
	delete(a.pending, namedToken(r, challengeCookie))
	a.mu.Unlock()
	a.cookie(w, r, challengeCookie, "", -1)
	if len(s.cookies()) > 0 {
		go a.callProvider(context.Background(), provider.Request{Mode: "post", Path: "/api/logout"}, s.cookies(), a.device)
	}
	musicJSON(w, 200, map[string]bool{"ok": true})
}

func decodeMusic(w http.ResponseWriter, r *http.Request, v any) bool {
	if strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) != "application/json" {
		musicError(w, 415, "请求需要 JSON 格式")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		musicError(w, 400, "请求数据无效或过大")
		return false
	}
	return true
}
func (a *MusicAPI) provider(w http.ResponseWriter, r *http.Request) {
	var op provider.Request
	if !decodeMusic(w, r, &op) {
		return
	}
	if !provider.Allowed(op.Path) || op.Path == "/api/logout" {
		musicError(w, 400, "不支持的网易云操作")
		return
	}
	if op.Path == "/api/login/qrcode/unikey" {
		a.startQR(w, r)
		return
	}
	if op.Path == "/api/login/qrcode/client/login" {
		a.checkQR(w, r, op)
		return
	}
	s := a.requestAccount(r)
	if op.Path == "/api/nos/token/alloc" {
		a.allocateUpload(w, r, s, op)
		return
	}
	if op.Account > 0 && s.Profile == nil && s.Values["MUSIC_U"] != "" {
		s.Profile, _ = a.profile(r.Context(), &s)
	}
	if op.Account != 0 && (s.Profile == nil || s.Profile.UserID != op.Account) {
		musicError(w, 409, "登录账号已切换")
		return
	}
	if op.Path == accountPath && op.Mode == "get" && s.Values["MUSIC_U"] != "" {
		a.account(w, r, s)
		return
	}
	raw, err := a.callSession(r, op, s)
	if err != nil {
		a.accountError(w, err, 502, err.Error())
		return
	}
	musicJSON(w, 200, raw)
}

func (a *MusicAPI) startQR(w http.ResponseWriter, r *http.Request) {
	op := provider.Request{Mode: "eapi", Path: "/api/login/qrcode/unikey", Data: map[string]any{"type": 3}}
	raw, set, err := a.callProvider(r.Context(), op, nil, a.device)
	if err != nil {
		musicError(w, 502, err.Error())
		return
	}
	var result struct{ Unikey string }
	if json.Unmarshal(raw, &result) != nil || result.Unikey == "" {
		musicJSON(w, 200, raw)
		return
	}
	now := time.Now()
	q := &challenge{key: result.Unikey, generation: a.requestAccount(r).Generation, expires: now.Add(5 * time.Minute)}
	q.session.accept(set)
	a.mu.Lock()
	for key, p := range a.pending {
		if now.After(p.expires) {
			delete(a.pending, key)
		}
	}
	if old := namedToken(r, challengeCookie); old != "" {
		delete(a.pending, old)
	}
	if len(a.pending) >= 256 {
		a.mu.Unlock()
		musicError(w, 429, "扫码中的设备较多，请稍后重试")
		return
	}
	token := randomToken()
	a.pending[token] = q
	a.mu.Unlock()
	a.cookie(w, r, challengeCookie, token, 300)
	musicJSON(w, 200, raw)
}
func (a *MusicAPI) checkQR(w http.ResponseWriter, r *http.Request, op provider.Request) {
	token := namedToken(r, challengeCookie)
	a.mu.Lock()
	q := a.pending[token]
	a.mu.Unlock()
	if q == nil || time.Now().After(q.expires) {
		musicJSON(w, 200, map[string]int{"code": 800})
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	key, _ := op.Data["key"].(string)
	if q.key == "" || q.key != key {
		musicJSON(w, 200, map[string]int{"code": 800})
		return
	}
	raw, set, err := a.callProvider(r.Context(), provider.Request{Mode: "eapi", Path: op.Path, Data: map[string]any{"type": 3, "key": key}}, q.session.cookies(), a.device)
	if err != nil {
		musicError(w, 502, err.Error())
		return
	}
	q.session.accept(set)
	var result struct{ Code int }
	_ = json.Unmarshal(raw, &result)
	if result.Code == 803 {
		if q.session.Values["MUSIC_U"] == "" {
			musicError(w, 502, "网易云未返回登录凭据")
			return
		}
		q.session.Profile, _ = a.profile(r.Context(), &q.session)
		if !a.replaceAccount(w, r, q.generation, q.session) {
			return
		}
	}
	if result.Code == 803 || result.Code == 800 {
		q.key = ""
		a.mu.Lock()
		delete(a.pending, token)
		a.mu.Unlock()
		a.cookie(w, r, challengeCookie, "", -1)
	}
	musicJSON(w, 200, raw)
}
func (a *MusicAPI) profile(ctx context.Context, s *credential) (*cloudProfile, error) {
	raw, set, err := a.callProvider(ctx, provider.Request{Mode: "get", Path: accountPath}, s.cookies(), a.device)
	s.accept(set)
	var result struct{ Profile *cloudProfile }
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &result) != nil || result.Profile == nil || result.Profile.UserID < 1 {
		return nil, errors.New("网易云账号未登录")
	}
	return result.Profile, nil
}
func (a *MusicAPI) importSession(w http.ResponseWriter, r *http.Request) {
	var v struct{ Cookie string }
	if !decodeMusic(w, r, &v) {
		return
	}
	var s credential
	parsed, err := http.ParseCookie(v.Cookie)
	if err != nil {
		musicError(w, 400, "登录凭据格式无效")
		return
	}
	s.accept(parsed)
	if s.Values["MUSIC_U"] == "" {
		musicError(w, 400, "缺少 MUSIC_U")
		return
	}
	s.Profile, err = a.profile(r.Context(), &s)
	if err != nil {
		musicError(w, 401, "网易云未接受该登录凭据")
		return
	}
	if !a.replaceAccount(w, r, a.requestAccount(r).Generation, s) {
		return
	}
	musicJSON(w, 200, s.Profile)
}

func (a *MusicAPI) OpenDownload(r *http.Request, id int64, quality string) (*http.Response, downloadMetadata, string, error) {
	if quality == "" {
		quality = "standard"
	}
	if id < 1 || !slices.Contains([]string{"standard", "higher", "exhigh", "lossless", "hires", "jymaster"}, quality) {
		return nil, downloadMetadata{}, "", errors.New("歌曲或音质无效")
	}
	s := a.current()
	if rev := r.Header.Get(revisionHeader); rev != "" && rev != s.Generation {
		return nil, downloadMetadata{}, "", changedAccount{s.Generation}
	}
	raw, err := a.callSession(r, provider.Request{Mode: "eapi", Path: "/api/song/enhance/download/url/v1", Data: map[string]any{"id": id, "level": quality, "immerseType": "c51"}}, s)
	if err != nil {
		return nil, downloadMetadata{}, "", err
	}
	var result struct {
		Code int
		Data struct {
			ID            int64
			Code          int
			URL, Type     string
			FreeTrialInfo json.RawMessage
		}
	}
	if json.Unmarshal(raw, &result) != nil || result.Code != 200 || result.Data.Code != 200 || result.Data.ID != id || result.Data.URL == "" || (len(result.Data.FreeTrialInfo) > 0 && string(result.Data.FreeTrialInfo) != "null") {
		return nil, downloadMetadata{}, "", errors.New("网易云未授予当前账号这首歌的下载权限")
	}
	ext := strings.ToLower(result.Data.Type)
	if !slices.Contains([]string{"mp3", "flac", "aac", "wav", "m4a"}, ext) {
		return nil, downloadMetadata{}, "", errors.New("下载音频格式不受支持")
	}
	metadata := a.trackMetadata(r, s, id)
	if err := a.checkAccount(s.Generation); err != nil {
		return nil, downloadMetadata{}, "", err
	}
	resp, err := getResource(r.Context(), result.Data.URL, "GET", "")
	if changed := a.checkAccount(s.Generation); changed != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return nil, downloadMetadata{}, "", changed
	}
	if err != nil {
		return nil, downloadMetadata{}, "", err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, downloadMetadata{}, "", fmt.Errorf("音频下载响应 HTTP %d", resp.StatusCode)
	}
	return resp, metadata, ext, nil
}

func (a *MusicAPI) trackMetadata(r *http.Request, s credential, id int64) downloadMetadata {
	meta := downloadMetadata{ID: id, Name: strconv.FormatInt(id, 10)}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	r = r.WithContext(ctx)
	defer cancel()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		raw, err := a.callSession(r, provider.Request{Mode: "get", Path: "/api/song/lyric", Query: url.Values{"id": {strconv.FormatInt(id, 10)}, "lv": {"1"}, "tv": {"-1"}}}, s)
		var lyrics struct{ Lrc struct{ Lyric string } }
		if err == nil && json.Unmarshal(raw, &lyrics) == nil {
			meta.Lyrics = lyrics.Lrc.Lyric
		}
	}()
	go func() {
		defer wg.Done()
		details, err := a.callSession(r, provider.Request{Mode: "eapi", Path: "/api/v3/song/detail", Data: map[string]any{"c": fmt.Sprintf(`[{"id":%d}]`, id)}}, s)
		var data struct {
			Songs []struct {
				ID      int64
				Name    string
				No, CD  json.RawMessage
				Artists []struct{ Name string }       `json:"ar"`
				Album   struct{ Name, PicURL string } `json:"al"`
			}
		}
		if err != nil || json.Unmarshal(details, &data) != nil || len(data.Songs) == 0 {
			return
		}
		t := data.Songs[0]
		if t.ID != id {
			return
		}
		if t.Name != "" {
			meta.Name = t.Name
		}
		var artists []string
		for _, ar := range t.Artists {
			artists = append(artists, ar.Name)
		}
		meta.Artist, meta.Album = strings.Join(artists, ", "), t.Album.Name
		discNo := func(raw json.RawMessage) int {
			p, _, _ := strings.Cut(strings.Trim(string(raw), `"`), "/")
			n, _ := strconv.Atoi(p)
			return max(0, n)
		}
		meta.Track, meta.Disc = discNo(t.No), discNo(t.CD)
		u, err := mediaURL(t.Album.PicURL)
		if err != nil {
			return
		}
		q := u.Query()
		q.Set("param", "500y500")
		u.RawQuery = q.Encode()
		resp, err := getResource(ctx, u.String(), "GET", "")
		if err != nil {
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return
		}
		const cap = 2 << 20
		image, err := io.ReadAll(io.LimitReader(resp.Body, cap+1))
		mime := http.DetectContentType(image)
		if err == nil && len(image) <= cap && (mime == "image/jpeg" || mime == "image/png") {
			meta.Cover = image
		}
	}()
	wg.Wait()
	return meta
}

func (a *MusicAPI) resource(w http.ResponseWriter, r *http.Request) {
	resp, err := getResource(r.Context(), r.URL.Query().Get("url"), r.Method, r.Header.Get("Range"))
	if err != nil {
		musicError(w, 502, err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		musicError(w, resp.StatusCode, "无法读取媒体资源")
		return
	}
	typ := resp.Header.Get("Content-Type")
	if !(strings.HasPrefix(typ, "audio/") || strings.HasPrefix(typ, "image/") && !strings.HasPrefix(typ, "image/svg") || strings.HasPrefix(typ, "video/") || typ == "application/octet-stream" || typ == "binary/octet-stream" || typ == "") {
		musicError(w, 415, "媒体格式不受支持")
		return
	}
	// Never serve active content under the application's origin.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=300")
	if typ == "" {
		typ = "application/octet-stream"
	}
	w.Header().Set("Content-Type", typ)
	for _, k := range []string{"Accept-Ranges", "Content-Length", "Content-Range", "Last-Modified", "ETag"} {
		if h := resp.Header.Get(k); h != "" {
			w.Header().Set(k, h)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != "HEAD" {
		_, _ = io.Copy(w, resp.Body)
	}
}
