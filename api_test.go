package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nas-cloudy/internal/provider"
)

// The fixture exercises the real QR, HTTP, logout, and restart paths without
// requesting a real NetEase account. No browser receives an upstream cookie.
func TestSharedAccountLifecycle(t *testing.T) {
	dir := t.TempDir()
	mode := "online"
	upstream := func(_ context.Context, op provider.Request, jar []*http.Cookie, _ string) (json.RawMessage, []*http.Cookie, error) {
		switch op.Path {
		case "/api/login/qrcode/unikey":
			return json.RawMessage(`{"code":200,"unikey":"key"}`), nil, nil
		case "/api/login/qrcode/client/login":
			return json.RawMessage(`{"code":803}`), []*http.Cookie{{Name: "MUSIC_U", Value: "original"}}, nil
		case accountPath:
			if mode == "offline" {
				return nil, nil, errors.New("offline")
			}
			if mode == "expired" {
				return json.RawMessage(`{"code":301}`), nil, nil
			}
			for _, cookie := range jar {
				if cookie.Name == "MUSIC_U" && cookie.Value == "second-account" {
					return json.RawMessage(`{"code":200,"profile":{"userId":77}}`), nil, nil
				}
			}
			return json.RawMessage(`{"code":200,"profile":{"userId":42,"nickname":"fixture"}}`), nil, nil
		case "/api/song/lyric":
			return json.RawMessage(`{"code":200}`), []*http.Cookie{{Name: "MUSIC_U", Value: "rotated"}}, nil
		case "/api/logout":
			return json.RawMessage(`{"code":200}`), nil, nil
		default:
			return nil, nil, errors.New("unexpected fixture operation")
		}
	}
	var mux *http.ServeMux
	open := func() *MusicAPI {
		a, err := NewMusicAPI(dir, "/openclaw/apps/cloudy/")
		if err != nil {
			t.Fatal(err)
		}
		a.callProvider = upstream
		mux = http.NewServeMux()
		a.Mount(mux)
		return a
	}
	send := func(method, path, body, revision string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if revision != "" {
			r.Header.Set(revisionHeader, revision)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s status %d, want %d: %s", path, w.Code, want, w.Body.String())
		}
		return w
	}
	const qrStart = `{"mode":"eapi","path":"/api/login/qrcode/unikey"}`
	const qrConfirm = `{"mode":"eapi","path":"/api/login/qrcode/client/login","data":{"key":"key"}}`
	const account = `{"mode":"get","path":"/api/nuser/account/get"}`
	a := open()
	old := a.current().Generation
	q1 := send("POST", "/api/provider", qrStart, old, nil, 200).Result().Cookies()[0]
	q2 := send("POST", "/api/provider", qrStart, old, nil, 200).Result().Cookies()[0]
	login := send("POST", "/api/provider", qrConfirm, old, q1, 200)
	rev := login.Header().Get(revisionHeader)
	if rev == "" || rev == old || strings.Contains(login.Body.String(), "original") {
		t.Fatal("unexpected login response")
	}
	send("POST", "/api/provider", qrConfirm, "", q2, 409)
	// Another browser has no account cookie, including after a restart.
	send("POST", "/api/provider", `{"mode":"get","path":"/api/song/lyric"}`, rev, nil, 200)
	a = open()
	s := a.current()
	if s.Generation != rev || s.Values["MUSIC_U"] != "rotated" {
		t.Fatal("shared session did not survive restart")
	}
	w := send("GET", "/api/session", "", "", nil, 200)
	if !strings.Contains(w.Body.String(), `"userId":42`) || strings.Contains(w.Body.String(), "rotated") {
		t.Fatal("second browser could not safely restore the account")
	}
	_, err := a.updateSession(rev, func(s *credential) bool { s.VerifiedAt = time.Time{}; return true })
	if err != nil {
		t.Fatal(err)
	}
	mode = "offline"
	if !strings.Contains(send("POST", "/api/provider", account, rev, nil, 200).Body.String(), `"userId":42`) {
		t.Fatal("upstream outage lost the saved profile")
	}
	send("POST", "/api/logout", "{}", old, nil, 409)
	if a.current().Generation != rev {
		t.Fatal("stale client logged out the current account")
	}
	send("POST", "/api/logout", "{}", rev, nil, 200)
	_, err = a.updateSession(rev, func(s *credential) bool { s.Values["MUSIC_U"] = "stale"; return true })
	if !errors.Is(err, errAccountChanged) {
		t.Fatal("late credential update accepted after logout")
	}
	a = open()
	if a.current().Values["MUSIC_U"] != "" {
		t.Fatal("restart revived a logged-out account")
	}
	mode = "online"
	q3 := send("POST", "/api/provider", qrStart, "", nil, 200).Result().Cookies()[0]
	newRev := send("POST", "/api/provider", qrConfirm, "", q3, 200).Header().Get(revisionHeader)
	switched := send("POST", "/api/account/import", `{"cookie":"MUSIC_U=second-account"}`, newRev, nil, 200)
	secondRev := switched.Header().Get(revisionHeader)
	if secondRev == newRev || !strings.Contains(send("GET", "/api/session", "", "", nil, 200).Body.String(), `"userId":77`) {
		t.Fatal("second account not shared with a fresh browser")
	}
	send("POST", "/api/logout", "{}", newRev, nil, 409)
	newRev = secondRev
	_, err = a.updateSession(newRev, func(s *credential) bool { s.VerifiedAt = time.Time{}; return true })
	if err != nil {
		t.Fatal(err)
	}
	mode = "expired"
	if !strings.Contains(send("POST", "/api/provider", account, newRev, nil, 200).Body.String(), `"profile":null`) {
		t.Fatal("ignored NetEase expiry")
	}
	if a.current().Values["MUSIC_U"] != "" {
		t.Fatal("revoked credential retained")
	}
	st, err := os.Stat(filepath.Join(a.dir, "account.json"))
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("shared credential file permissions")
	}
}

func TestMigrateBrowserAccountsOnce(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []int64
		want string
	}{{"one", []int64{1}, "key-1"}, {"same", []int64{3, 3}, "key-2"}, {"different", []int64{3, 9}, ""}} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			dir := filepath.Join(home, "netease-sessions")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, randomToken()+".json"), []byte("{"), 0600); err != nil {
				t.Fatal(err)
			}
			for i, id := range tc.ids {
				token := []string{"key-1", "key-2"}[i]
				legacy := credential{Profile: &cloudProfile{UserID: id}, Values: map[string]string{"MUSIC_U": token}, Until: time.Now().Add(time.Duration(i+1) * time.Hour)}
				raw, _ := json.Marshal(legacy)
				if err := os.WriteFile(filepath.Join(dir, randomToken()+".json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			a, err := NewMusicAPI(home, "/")
			if err != nil {
				t.Fatal(err)
			}
			if a.current().Values["MUSIC_U"] != tc.want {
				t.Fatal("migration selected the wrong account")
			}
			_, err = a.updateSession(a.current().Generation, func(s *credential) bool { *s = credential{Generation: randomToken()}; return true })
			if err != nil {
				t.Fatal(err)
			}
			a, err = NewMusicAPI(home, "/")
			if err != nil || a.current().Values["MUSIC_U"] != "" {
				t.Fatal("legacy browser file restored after logout")
			}
		})
	}
}

func TestDownloadRejectsStaleAccount(t *testing.T) {
	lib, err := openLibrary(t.TempDir(), t.TempDir(), "/cloudy/", true)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.root.Close()
	for _, stage := range []string{"before", "during"} {
		t.Run(stage, func(t *testing.T) {
			a, err := NewMusicAPI(t.TempDir(), "/cloudy/")
			if err != nil {
				t.Fatal(err)
			}
			version := a.current().Generation
			switchAccount := func() {
				_, err := a.updateSession(version, func(s *credential) bool {
					*s = credential{Generation: randomToken(), Values: map[string]string{"MUSIC_U": "other"}}
					return true
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			if stage == "before" {
				switchAccount()
			}
			calls := 0
			a.callProvider = func(_ context.Context, _ provider.Request, _ []*http.Cookie, _ string) (json.RawMessage, []*http.Cookie, error) {
				calls++
				switchAccount()
				return json.RawMessage(`{"code":200}`), nil, nil
			}
			r := httptest.NewRequest("POST", "/api/download", strings.NewReader(`{"id":42}`))
			r.Header.Set(revisionHeader, version)
			r.Header.Set("Accept", "application/x-ndjson")
			w := httptest.NewRecorder()
			lib.download(w, r, a.OpenDownload)
			if w.Code != 409 || w.Header().Get(revisionHeader) != a.current().Generation || !strings.Contains(w.Body.String(), errAccountChanged.Error()) {
				t.Fatal("download did not identify the changed account")
			}
			if stage == "before" && calls != 0 {
				t.Fatal("stale preflight reached upstream")
			}
		})
	}
}
