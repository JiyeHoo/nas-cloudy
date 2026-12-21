package netease

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
)

// The listener's session is NetEase's login cookie, MUSIC_U, which every
// request carries once signed in. The app keeps it in the system's
// keychain. Development builds and unsigned/ad-hoc signed macOS builds keep
// it in a private file instead: each rebuild or update gets a new ad-hoc
// signature, and the macOS keychain would prompt or lose access after every
// one of them. So does a Linux desktop without a keychain (no libsecret, or
// no Secret Service such as GNOME Keyring or KWallet running): the
// listener would sign in again at every launch otherwise.

// useSessionFile reports whether the session goes to the file from the
// start; tests swap it.
var useSessionFile = func() bool {
	return mygo.IsDev() || preferSessionFile()
}

// sessionSecrets is the keychain; tests swap it.
var sessionSecrets interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
} = mygo.Secrets

// userDataDir is where the session file goes; tests swap it.
var userDataDir = func() (string, error) { return mygo.App.Path(mygo.PathUserData) }

const sessionSecret = "netease-session"

func sessionFile() (string, error) {
	dir, err := userDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "session"), nil
}

// noKeychain reports whether err says there is no keychain to keep secrets
// in, as on a Linux desktop without a Secret Service.
func noKeychain(err error) bool { return errors.Is(err, errors.ErrUnsupported) }

func readSession() ([]byte, error) {
	if !useSessionFile() {
		b, err := sessionSecrets.Get(sessionSecret)
		if !noKeychain(err) {
			return b, err
		}
	}
	path, err := sessionFile()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func writeSession(b []byte) error {
	if !useSessionFile() {
		err := sessionSecrets.Set(sessionSecret, b)
		if !noKeychain(err) {
			return err
		}
	}
	path, err := sessionFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func deleteSession() {
	if !useSessionFile() && !noKeychain(sessionSecrets.Delete(sessionSecret)) {
		return
	}
	if path, err := sessionFile(); err == nil {
		os.Remove(path)
	}
}

var siteURL, _ = url.Parse(apiBase)

func init() {
	httpClient.Jar, _ = cookiejar.New(nil)
}

// RestoreSession puts the session from the keychain in the cookie jar, and
// reports whether there was one.
func RestoreSession() bool {
	if nas != nil {
		return nas.restore()
	}
	b, err := readSession()
	if err != nil || len(b) == 0 {
		diagf("restore session: none (%v)", err)
		return false
	}
	var cookies []*http.Cookie
	for _, part := range strings.Split(string(b), ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok {
			cookies = append(cookies, &http.Cookie{Name: name, Value: value, Path: "/"})
		}
	}
	httpClient.Jar.SetCookies(siteURL, cookies)
	diagf("restore session: kept %s, jar %s", diagCookies(cookies), diagSession())
	return true
}

// SaveSession keeps the login cookies of the jar in the keychain.
func SaveSession() error {
	if nas != nil {
		nas.mark(true)
		return nil
	}
	var parts []string
	for _, c := range httpClient.Jar.Cookies(siteURL) {
		if c.Name == "MUSIC_U" || c.Name == "__csrf" {
			parts = append(parts, c.Name+"="+c.Value)
		}
	}
	if len(parts) == 0 {
		diagf("save session: no session cookie")
		return errors.New("no session cookie")
	}
	err := writeSession([]byte(strings.Join(parts, "; ")))
	diagf("save session: %s, error %v", diagSession(), err)
	return err
}

// ClearSession forgets the session, here and in the keychain.
func ClearSession() {
	if nas != nil {
		// NetEase explicitly expired the shared credential. Only a user logout
		// should issue an upstream logout or change the NAS account selection.
		nas.mark(false)
		return
	}
	diagf("clear session: was %s", diagSession())
	httpClient.Jar.SetCookies(siteURL, []*http.Cookie{
		{Name: "MUSIC_U", Path: "/", MaxAge: -1},
		{Name: "__csrf", Path: "/", MaxAge: -1},
	})
	deleteSession()
}

// ErrBadCookie is ImportCookie's error for text that holds no MUSIC_U, or
// one NetEase no longer takes.
var ErrBadCookie = errors.New("netease: cookie holds no live session")

// parseCookie finds the session cookies in text pasted by the listener:
// a Cookie header ("MUSIC_U=…; __csrf=…; …", with or without "Cookie:"),
// or MUSIC_U's value alone. Cookies other than the session's are left out.
func parseCookie(text string) []*http.Cookie {
	text = strings.TrimSpace(text)
	if name, rest, ok := strings.Cut(text, ":"); ok && strings.EqualFold(strings.TrimSpace(name), "cookie") {
		text = strings.TrimSpace(rest)
	}
	text = strings.Trim(text, "\"'")
	if !strings.Contains(text, "=") {
		if text == "" || strings.ContainsAny(text, "; \t\r\n") {
			return nil
		}
		return []*http.Cookie{{Name: "MUSIC_U", Value: text, Path: "/"}}
	}
	var cookies []*http.Cookie
	music := false
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == ';' || r == '\n' || r == '\r' }) {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		name, value = strings.TrimSpace(name), strings.Trim(strings.TrimSpace(value), "\"")
		if !ok || value == "" || (name != "MUSIC_U" && name != "__csrf") {
			continue
		}
		music = music || name == "MUSIC_U"
		cookies = append(cookies, &http.Cookie{Name: name, Value: value, Path: "/"})
	}
	if !music {
		return nil
	}
	return cookies
}

// ImportCookie signs in with a session cookie copied from a browser signed
// in at music.163.com, for listeners with no phone app to scan a QR code
// with. It keeps the session as a QR login does and returns whose it is;
// a cookie NetEase does not take leaves nobody signed in, ErrBadCookie.
func ImportCookie(text string) (*Profile, error) {
	if nas != nil {
		return nas.importCookie(text)
	}
	cookies := parseCookie(text)
	if cookies == nil {
		return nil, ErrBadCookie
	}
	httpClient.Jar.SetCookies(siteURL, cookies)
	prof, err := Account()
	if err != nil || prof == nil {
		ClearSession()
		if err == nil {
			err = ErrBadCookie
		}
		return nil, err
	}
	if err := SaveSession(); err != nil {
		return prof, err
	}
	return prof, nil
}

type Profile struct {
	UserID    int64  `json:"userId"`
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatarUrl"`
}

// Account returns the profile of who is signed in, or nil.
func Account() (*Profile, error) {
	var res struct {
		Profile *Profile `json:"profile"`
	}
	err := get("/api/nuser/account/get", nil, &res)
	if err == nil && res.Profile == nil {
		diagf("account: NetEase knows no one by this session")
	}
	return res.Profile, err
}

// QRKey starts a QR code login: the code shows LoginURL(key). The login
// goes through the eapi, as the desktop client's does.
func QRKey() (string, error) {
	var res struct {
		Code   int    `json:"code"`
		Unikey string `json:"unikey"`
	}
	diagf("qr login: start, jar %s", diagSession())
	if err := eapiPost("/api/login/qrcode/unikey", map[string]any{"type": 3}, &res); err != nil {
		return "", err
	}
	if res.Unikey == "" {
		return "", fmt.Errorf("netease: no QR key (code %d)", res.Code)
	}
	return res.Unikey, nil
}

func LoginURL(key string) string { return "https://music.163.com/login?codekey=" + key }

// QR login states, as NetEase reports them.
const (
	QRExpired   = 800
	QRWaiting   = 801
	QRScanned   = 802
	QRConfirmed = 803
)

// QRCheck reports where the login of key is: a QR state, or another code
// with NetEase's message when it refuses. Once scanned, it names who
// scanned; once confirmed, the session cookie is in the jar.
func QRCheck(key string) (code int, msg, nickname, avatar string, err error) {
	var r struct {
		Code      int    `json:"code"`
		Message   string `json:"message"`
		Nickname  string `json:"nickname"`
		AvatarURL string `json:"avatarUrl"`
	}
	err = eapiPost("/api/login/qrcode/client/login", map[string]any{"key": key, "type": 3}, &r)
	return r.Code, r.Message, r.Nickname, r.AvatarURL, err
}

// Logout forgets the session at once, and ends it with NetEase too, which
// the listener need not wait for: another may sign in meanwhile, or the app
// quit.
func Logout() {
	if nas != nil {
		nas.clear()
		return
	}
	diagf("sign out")
	session := httpClient.Jar.Cookies(siteURL)
	ClearSession()
	go endSession(session)
}

// endSession ends session with NetEase. What NetEase sets in its answer is
// left: the jar may hold another listener's session by now.
func endSession(session []*http.Cookie) {
	req, err := http.NewRequest("POST", apiBase+"/api/logout", nil)
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", apiBase+"/")
	for _, c := range session {
		req.AddCookie(c)
	}
	start := time.Now()
	res, err := (&http.Client{Timeout: httpClient.Timeout, Transport: httpClient.Transport}).Do(req)
	if err != nil {
		diagReply(req.Method, req.URL.Path, start, nil, nil, err)
		return
	}
	defer res.Body.Close()
	var status apiError
	err = json.NewDecoder(res.Body).Decode(&status)
	diagReply(req.Method, req.URL.Path, start, res, &status, err)
}

// UserPlaylists returns the playlists a listener made, the liked songs
// first, and those they saved.
func UserPlaylists(uid int64) (made, saved []Playlist, err error) {
	all, err := allPlaylistPages(func(offset int) ([]Playlist, bool, error) {
		var res struct {
			Playlist []Playlist `json:"playlist"`
			More     bool       `json:"more"`
		}
		q := url.Values{"uid": {strconv.FormatInt(uid, 10)}, "limit": {strconv.Itoa(playlistPage)}, "offset": {strconv.Itoa(offset)}}
		if err := get("/api/user/playlist", q, &res); err != nil {
			return nil, false, err
		}
		return res.Playlist, res.More, nil
	})
	if err != nil {
		return nil, nil, err
	}
	for _, p := range all {
		if p.Subscribed {
			saved = append(saved, p)
		} else {
			made = append(made, p)
		}
	}
	return made, saved, nil
}

// playlistPage is how many of a listener's playlists NetEase sends at a
// time, and playlistPages how many times the app asks: past that, a list
// would take longer to load than anyone would scroll it.
const (
	playlistPage  = 200
	playlistPages = 25
)

// allPlaylistPages asks fetch for the pages of a listener's playlists, one
// after the other, until NetEase has no more. A playlist made or saved
// while the pages load can move one along into the next: it is kept once.
func allPlaylistPages(fetch func(offset int) ([]Playlist, bool, error)) ([]Playlist, error) {
	var out []Playlist
	seen := map[int64]bool{}
	for page := 0; page < playlistPages; page++ {
		lists, more, err := fetch(page * playlistPage)
		if err != nil {
			if page > 0 {
				// What came keeps: a list cut short beats none.
				return out, nil
			}
			return nil, err
		}
		for _, p := range lists {
			if !seen[p.ID] {
				seen[p.ID] = true
				out = append(out, p)
			}
		}
		if !more || len(lists) == 0 {
			break
		}
	}
	return out, nil
}

// RecommendedPlaylists returns the day's playlists picked for the listener.
func RecommendedPlaylists() ([]Playlist, error) {
	var res struct {
		Recommend []struct {
			Playlist
			Playcount float64 `json:"playcount"`
		} `json:"recommend"`
	}
	if err := get("/api/v1/discovery/recommend/resource", nil, &res); err != nil {
		return nil, err
	}
	out := make([]Playlist, len(res.Recommend))
	for i, r := range res.Recommend {
		out[i] = r.Playlist
		out[i].PlayCount = r.Playcount
	}
	return out, nil
}

// LikedIDs returns the songs a listener likes, in no order.
func LikedIDs(uid int64) ([]int64, error) {
	var res struct {
		Code int     `json:"code"`
		IDs  []int64 `json:"ids"`
	}
	if err := eapiPost("/api/song/like/get", map[string]any{"uid": strconv.FormatInt(uid, 10)}, &res); err != nil {
		return nil, err
	}
	if res.Code != 200 {
		return nil, fmt.Errorf("netease: liked songs: code %d", res.Code)
	}
	return res.IDs, nil
}

// Play is a song the listener played, on one of their devices.
type Play struct {
	Track Track
	At    time.Time
	// Device is the system NetEase names the device by: iphone, android,
	// osx, pc, web…
	Device string
}

// RecentPlays returns the songs the listener played last, on any device
// signed in as them, the latest first.
func RecentPlays(limit int) ([]Play, error) {
	var res struct {
		Code int `json:"code"`
		Data struct {
			List []struct {
				Data     Track `json:"data"`
				PlayTime int64 `json:"playTime"` // milliseconds
				Terminal struct {
					OS string `json:"os"`
				} `json:"multiTerminalInfo"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := eapiPost("/api/play-record/song/list", map[string]any{"limit": limit}, &res); err != nil {
		return nil, err
	}
	if res.Code != 200 {
		return nil, fmt.Errorf("netease: recent plays: code %d", res.Code)
	}
	plays := make([]Play, len(res.Data.List))
	songs := make([]Track, len(plays))
	for i, l := range res.Data.List {
		songs[i] = l.Data
		plays[i] = Play{At: time.UnixMilli(l.PlayTime), Device: l.Terminal.OS}
	}
	// They come without privileges, as the daily songs do.
	detailPrivileges(songs)
	for i := range plays {
		plays[i].Track = songs[i]
	}
	return plays, nil
}

// likeRequest is what likes a song on the website. The private FM's
// /api/radio/like answers 200 as well, but hearts given through it went out
// again hours later (#81), through the weapi too.
func likeRequest(id int64, like bool) (path string, data map[string]any) {
	return "/api/song/like", map[string]any{
		"trackId": strconv.FormatInt(id, 10), "like": strconv.FormatBool(like), "time": "3"}
}

// Like likes a song, adding it to the listener's liked songs, or unlikes it.
// A refusal is a *RefusedError, with NetEase's reason when it gives one: the
// liked songs full (#234), or a song of the cloud drive it won't take (#183).
func Like(id int64, like bool) error {
	var res struct {
		Code    int    `json:"code"`
		Msg     string `json:"msg"`
		Message string `json:"message"`
	}
	// The liked songs are a playlist too.
	playlistEdits.Lock()
	defer playlistEdits.Unlock()
	path, data := likeRequest(id, like)
	if err := weapiPost(path, data, &res); err != nil {
		return err
	}
	msg := cmp.Or(res.Msg, res.Message)
	DiagNote("LIKE song %d %t: code %d %q", id, like, res.Code, msg)
	if res.Code != 200 {
		return &RefusedError{Op: "like", Code: res.Code, Msg: msg}
	}
	return nil
}

// RefusedError is NetEase turning a request down, with the reason it gave.
type RefusedError struct {
	Op   string
	Code int
	Msg  string
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("netease: %s: code %d %s", e.Op, e.Code, e.Msg)
}

// Reason returns the reason NetEase gave for refusing err, in its own words
// for the listener, or "" if it gave none.
func Reason(err error) string {
	var r *RefusedError
	if !errors.As(err, &r) {
		return ""
	}
	msg := strings.TrimSpace(r.Msg)
	// A reason is a short sentence; anything else is no message for anyone.
	if utf8.RuneCountInString(msg) > 40 || strings.ContainsAny(msg, "{}<>") {
		return ""
	}
	return msg
}
