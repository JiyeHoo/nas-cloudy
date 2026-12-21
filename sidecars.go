package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"
)

// saveExports writes a cover, or one/two lyric files, to this listener's NAS
// download directory. Names never supply a path outside that directory.
func (s *nasLibrary) saveExports(w http.ResponseWriter, r *http.Request) {
	if s.root == nil {
		storageFail(w, 409, s.reason)
		return
	}
	var req struct {
		Files []struct {
			Name string
			Data []byte
		}
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 12<<20)).Decode(&req); err != nil || len(req.Files) < 1 || len(req.Files) > 2 {
		storageFail(w, 400, "文件为空或过大。")
		return
	}
	for _, file := range req.Files {
		if file.Name == "" || file.Name != path.Base(file.Name) || strings.Contains(file.Name, "\\") || !validExport(file.Name, file.Data) {
			storageFail(w, 400, "封面或歌词文件不符合格式。")
			return
		}
	}
	directory := selectedDirectory(r)
	if err := s.root.MkdirAll(directory, 0755); err != nil {
		storageFail(w, 409, "下载目录不可写。")
		return
	}
	folder, err := s.root.OpenRoot(directory)
	if err != nil {
		storageFail(w, 409, "无法打开硬盘下载目录。")
		return
	}
	defer folder.Close()
	var names, temporary []string
	defer func() {
		for _, t := range temporary {
			_ = folder.Remove(t)
		}
	}()
	s.commit.Lock()
	defer s.commit.Unlock()
	used := map[string]bool{}
	for _, file := range req.Files {
		tmp, name, err := newPartial(folder)
		if err != nil {
			storageFail(w, 409, "无法在下载目录创建文件。")
			return
		}
		temporary = append(temporary, name)
		_, err = tmp.Write(file.Data)
		closeErr := tmp.Close()
		if err != nil || closeErr != nil {
			storageFail(w, 409, "无法写入硬盘。")
			return
		}
		ext := strings.ToLower(path.Ext(file.Name))
		base := safeComponent(strings.TrimSuffix(file.Name, path.Ext(file.Name)))
		if base == "" {
			base = "Cloudy"
		}
		candidate := base + ext
		for count := 2; ; count++ {
			_, err := folder.Lstat(candidate)
			if errors.Is(err, fs.ErrNotExist) && !used[candidate] {
				break
			}
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				storageFail(w, 409, "无法读取下载目录。")
				return
			}
			candidate = fmt.Sprintf("%s (%d)%s", base, count, ext)
		}
		names = append(names, candidate)
		used[candidate] = true
	}
	for i, tmp := range temporary {
		if err := folder.Rename(tmp, names[i]); err != nil {
			for _, prev := range names[:i] {
				_ = folder.Remove(prev)
			}
			storageFail(w, 409, "无法保存到硬盘。")
			return
		}
	}
	for i, n := range names {
		names[i] = path.Join(directory, n)
	}
	storageJSON(w, 201, map[string]any{"paths": names})
}
func validExport(name string, data []byte) bool {
	if len(data) == 0 || len(data) > 8<<20 {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".lrc", ".srt", ".txt":
		return len(data) <= 2<<20 && utf8.Valid(data) && !bytes.ContainsRune(data, '\x00')
	case ".jpg", ".jpeg":
		return http.DetectContentType(data) == "image/jpeg"
	case ".png":
		return http.DetectContentType(data) == "image/png"
	case ".gif":
		return http.DetectContentType(data) == "image/gif"
	default:
		return false
	}
}
