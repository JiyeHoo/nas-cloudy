package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"nas-cloudy/internal/media"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unicode"
)

const defaultDirectory = "音乐"
const preferenceCookie = "cloudy_download_directory"
const maxDownloadSize int64 = 700 << 20

type nasLibrary struct {
	root                        *os.Root
	display, cookiePath, reason string
	slots                       chan struct{}
	commit                      sync.Mutex
}

type downloadMetadata struct {
	ID                          int64
	Name, Artist, Album, Lyrics string
	Track, Disc                 int
	Cover                       []byte
}
type songOpener func(*http.Request, int64, string) (*http.Response, downloadMetadata, string, error)

func openLibrary(workspace, home, cookiePath string, preview bool) (*nasLibrary, error) {
	lib := &nasLibrary{cookiePath: cookiePath, slots: make(chan struct{}, 2)}
	absolute, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(absolute)
	if err != nil {
		lib.reason = "授权的数据目录不可用，请在 NAS 应用中心检查机械硬盘。"
		return lib, nil
	}
	keep := false
	defer func() {
		if !keep {
			_ = r.Close()
		}
	}()
	display, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	private, err := filepath.EvalSymlinks(home)
	if err != nil {
		return nil, err
	}
	private, err = filepath.Abs(private)
	if err != nil {
		return nil, err
	}
	if display == "/" || containsPath(display, private) || containsPath(private, display) {
		return nil, errors.New("授权工作目录和应用私有目录须相互独立")
	}
	lib.display = display
	st, err := r.Stat(".")
	if err != nil {
		return nil, err
	}
	h, err := os.Stat(home)
	if err != nil {
		return nil, err
	}
	if !preview && st.Sys().(*syscall.Stat_t).Dev == h.Sys().(*syscall.Stat_t).Dev {
		lib.reason = "当前工作区位于系统盘。请在 NAS 应用中心将 Cloudy 数据目录迁移到机械硬盘，再打开下载。"
		return lib, nil
	}
	lib.root = r
	keep = true
	return lib, nil
}

func containsPath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (s *nasLibrary) routes(mux *http.ServeMux, open songOpener) {
	mux.HandleFunc("GET /api/settings", s.settings)
	mux.HandleFunc("PATCH /api/settings", s.changeSettings)
	mux.HandleFunc("GET /api/local", s.local)
	mux.HandleFunc("GET /api/local/media", s.serveMedia)
	mux.HandleFunc("GET /api/local/cover", s.cover)
	mux.HandleFunc("GET /api/local/lyrics", s.lyrics)
	mux.HandleFunc("POST /api/exports", s.saveExports)
	mux.HandleFunc("DELETE /api/download", s.removeDownload)
	mux.HandleFunc("POST /api/download", func(w http.ResponseWriter, r *http.Request) { s.download(w, r, open) })
}

func storageJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func storageFail(w http.ResponseWriter, status int, msg string) {
	storageJSON(w, status, map[string]string{"error": msg})
}

func validRelative(p string) bool {
	if !fs.ValidPath(p) || len(p) > 512 || strings.ContainsAny(p, "\\:") || strings.ContainsFunc(p, unicode.IsControl) {
		return false
	}
	if p == "." {
		return true
	}
	for _, part := range strings.Split(p, "/") {
		if len(part) > 200 || strings.HasPrefix(part, ".") || strings.TrimSpace(part) == "" {
			return false
		}
	}
	return true
}
func selectedDirectory(r *http.Request) string {
	if c, err := r.Cookie(preferenceCookie); err == nil {
		p, err := base64.RawURLEncoding.DecodeString(c.Value)
		if err == nil && validRelative(string(p)) {
			return string(p)
		}
	}
	return defaultDirectory
}
func (s *nasLibrary) writeSettings(w http.ResponseWriter, dir string) {
	var free uint64
	// Use the pinned folder, including when Relay passed /proc/self/cwd.
	if s.root != nil {
		if f, e := s.root.Open("."); e == nil {
			var info syscall.Statfs_t
			if syscall.Fstatfs(int(f.Fd()), &info) == nil {
				free = uint64(info.Bavail) * uint64(info.Bsize)
			}
			_ = f.Close()
		}
	}
	storageJSON(w, 200, map[string]any{"directory": dir, "workspace": s.display, "available": s.root != nil, "reason": s.reason, "freeBytes": free})
}
func (s *nasLibrary) settings(w http.ResponseWriter, r *http.Request) {
	s.writeSettings(w, selectedDirectory(r))
}
func (s *nasLibrary) changeSettings(w http.ResponseWriter, r *http.Request) {
	if s.root == nil {
		storageFail(w, 409, s.reason)
		return
	}
	var v struct {
		Directory string `json:"directory"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&v) != nil || !validRelative(v.Directory) {
		storageFail(w, 400, "请输入授权工作区内的相对文件夹名，例如 音乐/下载。")
		return
	}
	if err := s.root.MkdirAll(v.Directory, 0755); err != nil {
		storageFail(w, 400, "无法在授权硬盘中创建或打开该文件夹。")
		return
	}
	d, err := s.root.OpenRoot(v.Directory)
	if err != nil {
		storageFail(w, 400, "文件夹不可用。")
		return
	}
	defer d.Close()
	f, n, err := newPartial(d)
	if err != nil {
		storageFail(w, 409, "该目录不可写，请选择硬盘上有写入权限的文件夹。")
		return
	}
	_ = f.Close()
	_ = d.Remove(n)
	http.SetCookie(w, &http.Cookie{Name: preferenceCookie, Value: base64.RawURLEncoding.EncodeToString([]byte(v.Directory)), Path: s.cookiePath, MaxAge: 31536000, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
	s.writeSettings(w, v.Directory)
}

type localTrack struct {
	Downloaded bool   `json:"downloaded"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	URL        string `json:"url"`
	Size       int64  `json:"size"`
	Artist     string `json:"artist,omitempty"`
	Album      string `json:"album,omitempty"`
	SongID     int64  `json:"songId,omitempty"`
	Duration   int64  `json:"durationMs,omitempty"`
	Track      int    `json:"track,omitempty"`
	Disc       int    `json:"disc,omitempty"`
	CoverURL   string `json:"coverUrl,omitempty"`
	LyricsURL  string `json:"lyricsUrl,omitempty"`
}

var audioTypes = map[string]string{
	".mp3": "audio/mpeg", ".flac": "audio/flac", ".m4a": "audio/mp4", ".mp4": "audio/mp4", ".aac": "audio/aac",
	".wav": "audio/wav", ".ogg": "audio/ogg", ".opus": "audio/ogg", ".aiff": "audio/aiff", ".aif": "audio/aiff",
	".m4b": "audio/mp4", ".aifc": "audio/aiff", ".wma": "audio/x-ms-wma", ".dsf": "audio/x-dsf", ".dff": "audio/x-dff",
}

func (s *nasLibrary) local(w http.ResponseWriter, r *http.Request) {
	items := []localTrack{}
	if s.root == nil {
		storageJSON(w, 200, map[string]any{"items": items, "reason": s.reason})
		return
	}
	dir := selectedDirectory(r)
	visited := 0
	limited := false
	err := fs.WalkDir(s.root.FS(), ".", func(p string, e fs.DirEntry, walkErr error) error {
		if r.Context().Err() != nil {
			return r.Context().Err()
		}
		if walkErr != nil {
			if p == "." {
				return walkErr
			}
			return nil
		}
		if !validRelative(p) {
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		visited++
		if visited > 30000 || len(items) >= 5000 {
			limited = true
			return fs.SkipAll
		}
		if e.IsDir() || !e.Type().IsRegular() || audioTypes[strings.ToLower(path.Ext(p))] == "" {
			return nil
		}
		song, st, err := s.inspect(p)
		if err == nil {
			query := "?path=" + url.QueryEscape(p)
			row := localTrack{Downloaded: dir == "." || strings.HasPrefix(p, dir+"/"), ID: p, Path: p, Name: shortText(song.Title), Artist: shortText(song.Artist), Album: shortText(song.Album), SongID: song.NeteaseID, Duration: song.Duration.Milliseconds(), Track: song.Track, Disc: song.Disc, URL: "./api/local/media" + query, Size: st.Size()}
			if len(song.Picture) > 0 {
				row.CoverURL = "./api/local/cover" + query
			}
			if song.Lyrics != "" {
				row.LyricsURL = "./api/local/lyrics" + query
			}
			items = append(items, row)
		}
		return nil
	})
	if err != nil {
		storageFail(w, 503, "读取机械硬盘失败，请检查挂载。")
		return
	}
	storageJSON(w, 200, map[string]any{"items": items, "truncated": limited})
}
func (s *nasLibrary) serveMedia(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	typ := audioTypes[strings.ToLower(path.Ext(p))]
	if s.root == nil || !validRelative(p) || typ == "" {
		http.NotFound(w, r)
		return
	}
	f, err := s.root.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": path.Base(p)}))
	http.ServeContent(w, r, path.Base(p), st.ModTime(), f)
}
func shortText(value string) string {
	if len(value) <= 1024 {
		return value
	}
	return strings.ToValidUTF8(value[:1024], "")
}
func (s *nasLibrary) inspect(p string) (*media.Song, os.FileInfo, error) {
	if s.root == nil || !validRelative(p) || audioTypes[strings.ToLower(path.Ext(p))] == "" {
		return nil, nil, fs.ErrNotExist
	}
	f, err := s.root.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, nil, fs.ErrNotExist
	}
	return media.Read(f, st.Size(), p), st, nil
}
func (s *nasLibrary) cover(w http.ResponseWriter, r *http.Request) {
	song, info, err := s.inspect(r.URL.Query().Get("path"))
	if err != nil || len(song.Picture) == 0 {
		http.NotFound(w, r)
		return
	}
	typ := http.DetectContentType(song.Picture)
	if !slices.Contains([]string{"image/jpeg", "image/png", "image/webp", "image/gif"}, typ) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	http.ServeContent(w, r, "cover", info.ModTime(), bytes.NewReader(song.Picture))
}
func (s *nasLibrary) lyrics(w http.ResponseWriter, r *http.Request) {
	song, _, err := s.inspect(r.URL.Query().Get("path"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	storageJSON(w, 200, map[string]string{"lyrics": song.Lyrics})
}
func safeComponent(s string) string {
	s = strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || strings.ContainsRune("\\/:*?\"<>|", c) {
			return '-'
		}
		return c
	}, s))
	s = strings.Trim(s, ". _-")
	if len(s) > 175 {
		s = strings.TrimRight(strings.ToValidUTF8(s[:175], ""), " .")
	}
	return s
}

// The five template fields and first-artist folder convention follow Cloudy's
// download.Layout. Both provider metadata and literal template text are cleaned.
func layoutPart(pattern string, tr downloadMetadata, folder bool) string {
	artist := tr.Artist
	if folder {
		artist, _, _ = strings.Cut(artist, ", ")
	}
	if artist == "" {
		artist = "未知歌手"
	}
	album := tr.Album
	if album == "" {
		album = "未知专辑"
	}
	title := tr.Name
	if title == "" {
		title = "未知歌曲"
	}
	num := func(v int) string {
		if v <= 0 {
			return ""
		}
		return fmt.Sprintf("%02d", v)
	}
	replacer := strings.NewReplacer("{title}", title, "{artist}", artist, "{album}", album, "{track}", num(tr.Track), "{disc}", num(tr.Disc))
	return safeComponent(replacer.Replace(pattern))
}
func downloadLayout(folder, name string, tr downloadMetadata) (string, string, error) {
	if len(folder) > 256 || len(name) > 160 || strings.ContainsAny(name, "/\\") || strings.HasPrefix(folder, "/") {
		return "", "", errors.New("下载命名模板无效。")
	}
	var parts []string
	for _, seg := range strings.Split(strings.ReplaceAll(folder, "\\", "/"), "/") {
		if seg == "." || seg == ".." {
			return "", "", errors.New("文件夹模板必须位于下载目录内。")
		}
		if component := layoutPart(seg, tr, true); component != "" {
			parts = append(parts, component)
		}
	}
	dir := path.Join(parts...)
	if dir != "" && !validRelative(dir) {
		return "", "", errors.New("文件夹模板生成的目录过长。")
	}
	out := layoutPart(name, tr, false)
	if out == "" {
		out = layoutPart("{artist} - {title}", tr, false)
	}
	return dir, out, nil
}
func newPartial(root *os.Root) (*os.File, string, error) {
	var b [12]byte
	if _, e := rand.Read(b[:]); e != nil {
		return nil, "", e
	}
	n := ".cloudy-" + hex.EncodeToString(b[:]) + ".part"
	f, err := root.OpenFile(n, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0644)
	return f, n, err
}

func (s *nasLibrary) download(w http.ResponseWriter, r *http.Request, open songOpener) {
	out, r := newDownloadProgress(w, r)
	defer out.close()
	if s.root == nil {
		out.fail(409, s.reason)
		return
	}
	var v struct {
		ID      int64  `json:"id"`
		Quality string `json:"quality"`
		Folder  string `json:"folder"`
		Name    string `json:"name"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&v) != nil || v.ID < 1 {
		out.fail(400, "歌曲 ID 无效。")
		return
	}
	if v.Quality == "" {
		v.Quality = "standard"
	}
	if !slices.Contains([]string{"standard", "higher", "exhigh", "lossless", "hires", "jyeffect", "sky", "jymaster", "dolby"}, v.Quality) {
		out.fail(400, "音质选项无效。")
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		out.fail(429, "已有两首歌曲正在下载，请稍后重试。")
		return
	}
	resp, meta, ext, err := open(r, v.ID, v.Quality)
	if err != nil {
		var changed changedAccount
		if errors.As(err, &changed) {
			w.Header().Set(revisionHeader, changed.revision)
			out.fail(http.StatusConflict, err.Error())
			return
		}
		out.fail(502, err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.ContentLength > maxDownloadSize {
		out.fail(502, "音乐服务未返回完整且可下载的音频。")
		return
	}
	ext = "." + strings.TrimPrefix(strings.ToLower(ext), ".")
	if audioTypes[ext] == "" {
		out.fail(502, "服务返回了不支持的音频格式。")
		return
	}
	folder, title, err := downloadLayout(v.Folder, v.Name, meta)
	if err != nil {
		out.fail(400, err.Error())
		return
	}
	dir := path.Join(selectedDirectory(r), folder)
	if !validRelative(dir) {
		out.fail(400, "下载目录过长。")
		return
	}
	if err := s.root.MkdirAll(dir, 0755); err != nil {
		out.fail(409, "硬盘目录不可写。")
		return
	}
	dest, err := s.root.OpenRoot(dir)
	if err != nil {
		out.fail(409, "硬盘目录不可用。")
		return
	}
	defer dest.Close()
	f, tmp, err := newPartial(dest)
	if err != nil {
		out.fail(409, "下载目录不可写。")
		return
	}
	defer dest.Remove(tmp)
	out.begin(resp.ContentLength)
	count, copyErr := io.Copy(io.MultiWriter(f, out), io.LimitReader(resp.Body, maxDownloadSize+1))
	defer f.Close()
	if copyErr != nil || count < 1 || count > maxDownloadSize || (resp.ContentLength >= 0 && count != resp.ContentLength) {
		out.fail(502, "下载未完成，请检查网络和硬盘空间后重试。")
		return
	}
	var prefix [12]byte
	n, _ := f.ReadAt(prefix[:], 0)
	if !audioSignature(prefix[:n], ext) {
		out.fail(502, "服务返回的数据不是有效音频。")
		return
	}
	if ext == ".mp3" || ext == ".flac" {
		tagged, taggedName, err := newPartial(dest)
		if err != nil {
			out.fail(409, "没有空间保存标签。")
			return
		}
		defer dest.Remove(taggedName)
		count, err = media.WriteTags(tagged, f, count, ext, media.Tags{Title: meta.Name, Artist: meta.Artist, Album: meta.Album, ID: v.ID, Track: meta.Track, Disc: meta.Disc, Lyrics: meta.Lyrics, Cover: meta.Cover})
		closeErr := tagged.Close()
		if err != nil || closeErr != nil {
			out.fail(502, "保存歌曲标签失败，音频可能已损坏或磁盘空间不足。")
			return
		}
		tmp = taggedName
	}
	if err = f.Close(); err != nil {
		out.fail(409, "硬盘写入未完成。")
		return
	}
	file := title + ext
	// Other Cloudy downloads may finish simultaneously. Commit in the pinned
	// directory under a short lock; preserve any previously completed track.
	s.commit.Lock()
	defer s.commit.Unlock()
	for i := 2; ; i++ {
		_, e := dest.Lstat(file)
		if errors.Is(e, fs.ErrNotExist) {
			break
		}
		if e != nil {
			out.fail(409, "硬盘目录不可用。")
			return
		}
		file = fmt.Sprintf("%s (%d)%s", title, i, ext)
	}
	if r.Context().Err() != nil {
		out.fail(499, "下载已取消。")
		return
	}
	if err := dest.Rename(tmp, file); err != nil {
		out.fail(409, "写入机械硬盘失败，请检查剩余空间。")
		return
	}
	out.complete(path.Join(dir, file), count)
}

func audioSignature(head []byte, ext string) bool {
	switch ext {
	case ".mp3":
		return bytes.HasPrefix(head, []byte("ID3")) || len(head) >= 2 && head[0] == 255 && head[1]&224 == 224
	case ".flac":
		return bytes.HasPrefix(head, []byte("fLaC"))
	case ".m4a":
		return len(head) >= 8 && string(head[4:8]) == "ftyp"
	case ".wav":
		return len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:]) == "WAVE"
	case ".aac":
		return len(head) >= 2 && head[0] == 255 && head[1]&246 == 240
	}
	return false
}

// removeDownload unlinks just the confirmed audio file under this browser's
// selected download directory. An adjacent LRC or cover may be the user's own.
func (s *nasLibrary) removeDownload(w http.ResponseWriter, r *http.Request) {
	if s.root == nil {
		storageFail(w, 409, s.reason)
		return
	}
	p := r.URL.Query().Get("path")
	dir := selectedDirectory(r)
	rel := p
	if dir != "." {
		var ok bool
		rel, ok = strings.CutPrefix(p, dir+"/")
		if !ok {
			storageFail(w, 403, "只能删除当前下载目录中的歌曲。")
			return
		}
	}
	if !validRelative(rel) || audioTypes[strings.ToLower(path.Ext(rel))] == "" {
		storageFail(w, 400, "歌曲路径无效。")
		return
	}
	// Open the selected subtree first, so a symlink into a different part of
	// the (broader) app workspace cannot extend the deletion boundary.
	base, err := s.root.OpenRoot(dir)
	if err != nil {
		storageFail(w, 409, "下载目录不可用。")
		return
	}
	defer base.Close()
	folder, err := base.OpenRoot(path.Dir(rel))
	if err != nil {
		storageFail(w, 404, "歌曲目录不存在。")
		return
	}
	defer folder.Close()
	name := path.Base(rel)
	s.commit.Lock()
	defer s.commit.Unlock()
	st, err := folder.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		storageJSON(w, 200, map[string]string{"removed": p})
		return
	}
	if err != nil || !st.Mode().IsRegular() {
		storageFail(w, 409, "仅可删除普通音频文件。")
		return
	}
	if err = folder.Remove(name); err != nil {
		storageFail(w, 409, "无法从硬盘删除歌曲。")
		return
	}
	storageJSON(w, 200, map[string]string{"removed": p})
}
