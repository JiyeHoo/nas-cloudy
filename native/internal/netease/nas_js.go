package netease

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"syscall/js"
	"time"
)

type nasBrowser struct {
	base      *url.URL
	browser   http.RoundTripper
	accountMu sync.Mutex
	revision  string
	wake      chan struct{}
}

func init() {
	href := js.Global().Get("location").Get("href").String()
	page, err := url.Parse(href)
	if err != nil || page.Host == "" {
		return
	}
	b := &nasBrowser{base: page.ResolveReference(&url.URL{Path: "./"}), browser: http.DefaultTransport, wake: make(chan struct{}, 1)}
	http.DefaultTransport = b
	nas = b
}
func (b *nasBrowser) endpoint(path string) *url.URL {
	return b.base.ResolveReference(&url.URL{Path: path})
}

// Media and covers returned by the service are fetched by several packages,
// including the player. Route them through the same gateway mount for CORS and Range.
func (b *nasBrowser) RoundTrip(r *http.Request) (*http.Response, error) {
	host := strings.ToLower(r.URL.Hostname())
	if r.URL.Host == b.base.Host {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, b.endpoint("api/").Path) {
			return b.browser.RoundTrip(r)
		}
		b.accountMu.Lock()
		rev := b.revision
		b.accountMu.Unlock()
		req := r.Clone(r.Context())
		if rev != "" {
			req.Header.Set("X-Cloudy-Account-Version", rev)
		}
		reply, err := b.browser.RoundTrip(req)
		if err == nil {
			if next := reply.Header.Get("X-Cloudy-Account-Version"); next != "" {
				if reply.StatusCode == http.StatusConflict {
					b.wakeAccount()
				} else if reply.StatusCode == http.StatusOK {
					b.accountMu.Lock()
					if b.revision == rev {
						b.revision = next
					}
					b.accountMu.Unlock()
				}
			}
		}
		return reply, err
	}
	if strings.HasSuffix(host, ".music.126.net") || strings.HasSuffix(host, ".music.127.net") || strings.HasSuffix(host, ".music.163.com") {
		routed := r.Clone(r.Context())
		routed.URL = b.endpoint("api/resource")
		routed.URL.RawQuery = url.Values{"url": {r.URL.String()}}.Encode()
		routed.Header = http.Header{}
		if value := r.Header.Get("Range"); value != "" {
			routed.Header.Set("Range", value)
		}
		return b.browser.RoundTrip(routed)
	}
	// External public data, e.g. word-timed lyrics, uses ordinary browser CORS.
	return b.browser.RoundTrip(r)
}
func (b *nasBrowser) request(ctx context.Context, method, path string, v any, out any) error {
	var body io.Reader
	if v != nil {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.endpoint(path).String(), body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("js.fetch:credentials", "same-origin")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		var e struct{ Error string }
		_ = json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&e)
		if e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("NAS 请求失败（HTTP %d）", res.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}
func (b *nasBrowser) call(ctx context.Context, mode, path string, q url.Values, data map[string]any, account int64, out any, check bool) error {
	input := map[string]any{"mode": mode, "path": path, "query": q, "data": data, "account": account}
	var raw json.RawMessage
	if err := b.request(ctx, "POST", "api/provider", input, &raw); err != nil {
		return err
	}
	if check {
		var status apiError
		if err := json.Unmarshal(raw, &status); err != nil {
			return err
		}
		if err := status.check(path); err != nil {
			return err
		}
	}
	return json.Unmarshal(raw, out)
}
func (b *nasBrowser) mark(signed bool) {
	// Desktop-only helpers test the presence of a local jar entry. This sentinel
	// scopes their in-memory caches, and is never sent as a provider credential.
	cookie := &http.Cookie{Name: "MUSIC_U", Path: "/", Value: "nas-session"}
	if !signed {
		cookie.MaxAge = -1
	}
	httpClient.Jar.SetCookies(siteURL, []*http.Cookie{cookie})
	cloudUser.Lock()
	cloudUser.id = 0
	cloudUser.session = ""
	cloudUser.Unlock()
}

type browserAccount struct {
	SignedIn   bool
	Profile    *Profile
	Generation string
}

func (b *nasBrowser) session() (browserAccount, bool, error) {
	b.accountMu.Lock()
	before := b.revision
	b.accountMu.Unlock()
	var s browserAccount
	if err := b.request(context.Background(), "GET", "api/session", nil, &s); err != nil {
		return s, false, err
	}
	b.accountMu.Lock()
	defer b.accountMu.Unlock()
	if b.revision != before {
		return s, false, nil
	}
	b.revision = s.Generation
	return s, before != s.Generation && (before != "" || s.SignedIn), nil
}

func (b *nasBrowser) restore() bool {
	s, _, err := b.session()
	if err != nil {
		return false
	}
	b.mark(s.SignedIn)
	return s.SignedIn
}

func (b *nasBrowser) wakeAccount() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// Reconcile on return to the app or when an API operation observes an account
// switch. Hidden tabs create no heartbeat or provider traffic.
func (b *nasBrowser) watchAccount(changed func(*Profile)) {
	doc := js.Global().Get("document")
	wake := js.FuncOf(func(this js.Value, args []js.Value) any {
		if !doc.Get("hidden").Bool() {
			b.wakeAccount()
		}
		return nil
	})
	doc.Call("addEventListener", "visibilitychange", wake)
	js.Global().Call("addEventListener", "focus", wake)
	b.accountMu.Lock()
	missedBoot := b.revision == ""
	b.accountMu.Unlock()
	if missedBoot {
		b.wakeAccount()
	}
	go func() {
		for range b.wake {
			time.Sleep(100 * time.Millisecond)
			select {
			case <-b.wake:
			default:
			}
			s, switched, err := b.session()
			if err != nil || !switched {
				continue
			}
			b.mark(s.SignedIn)
			if s.SignedIn && s.Profile == nil {
				s.Profile, _ = Account()
			}
			changed(s.Profile)
		}
	}()
}
func (b *nasBrowser) clear() error {
	if err := b.request(context.Background(), "POST", "api/logout", map[string]bool{}, nil); err != nil {
		return err
	}
	b.mark(false)
	return nil
}
func (b *nasBrowser) importCookie(text string) (*Profile, error) {
	cookies := parseCookie(text)
	if len(cookies) == 0 {
		return nil, ErrBadCookie
	}
	var parts []string
	for _, c := range cookies {
		parts = append(parts, c.Name+"="+c.Value)
	}
	var p Profile
	if err := b.request(context.Background(), "POST", "api/account/import", map[string]string{"cookie": strings.Join(parts, "; ")}, &p); err != nil {
		return nil, err
	}
	b.mark(true)
	return &p, nil
}

func (b *nasBrowser) upload(ctx context.Context, path string, size int64, ticket string, progress func(int64, int64)) error {
	const limit = 128 << 20
	if size <= 0 || size > limit {
		return errors.New("浏览器单次云盘上传支持 128 MiB 以内的音频")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	req, err := http.NewRequestWithContext(ctx, "POST", b.endpoint("api/cloud/content").String(), &progressReader{ctx: ctx, r: f, total: size, progress: progress})
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Cloudy-Upload", ticket)
	req.ContentLength = size
	reply, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer reply.Body.Close()
	if reply.StatusCode != 200 {
		var problem struct{ Error string }
		_ = json.NewDecoder(reply.Body).Decode(&problem)
		if problem.Error != "" {
			return errors.New(problem.Error)
		}
		return fmt.Errorf("上传服务返回 HTTP %d", reply.StatusCode)
	}
	return nil
}
