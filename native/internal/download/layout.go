package download

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"netease-music-mygo/internal/netease"
)

// Layout is how downloads are put in the download folder: Folder, the
// folders a song goes in, and Name, what its file is called, each a
// template of the song's details (#83). Folder's "/" parts folders; empty,
// songs go in the folder itself. Name empty is DefaultName.
//
//	{title}  the song's name
//	{artist} its artists, "A, B"; in Folder, the first alone
//	{album}  its album
//	{track}  its number in the album, two digits
//	{disc}   its disc's
type Layout struct {
	Folder string
	Name   string
}

// DefaultName is what a song's file was always called.
const DefaultName = "{artist} - {title}"

// The presets the settings offer, the first of each the default.
var (
	FolderPresets = []string{"", "{artist}", "{artist}/{album}", "{album}"}
	NamePresets   = []string{DefaultName, "{title} - {artist}", "{track} - {title}", "{title}"}
)

// maxRel is how long a song's path in the download folder may run, in
// characters, so as to stay well under Windows' 260 with the folder's own.
const maxRel = 160

// RelPath is where tr, of format ext, goes in the download folder by l: its
// folders and file name, joined by the system's separator. A template that
// says nothing of the song, or leaves a path too long, falls back to the
// folder itself and DefaultName.
func (l Layout) RelPath(tr netease.Track, ext string) string {
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")
	name := strings.TrimSpace(l.Name)
	if name == "" {
		name = DefaultName
	}
	file := fill(name, tr, false)
	if file == "" {
		file = fill(DefaultName, tr, false)
	}
	parts := []string{}
	for _, seg := range strings.Split(strings.ReplaceAll(l.Folder, "\\", "/"), "/") {
		if seg = strings.TrimSpace(seg); seg == "" {
			continue
		}
		if f := fill(seg, tr, true); f != "" {
			parts = append(parts, truncate(f, 60))
		}
	}
	parts = append(parts, truncate(file, 120)+"."+ext)
	rel := filepath.Join(parts...)
	if utf8.RuneCountInString(rel) > maxRel {
		return FileName(tr, ext)
	}
	return rel
}

// fill is a template filled with tr's details, made a name a file system
// takes: "" if nothing of the song is in it.
func fill(tmpl string, tr netease.Track, folder bool) string {
	artist := strings.TrimSpace(tr.ArtistNames())
	if folder && len(tr.Artists) > 0 {
		artist = strings.TrimSpace(tr.Artists[0].Name)
	}
	if artist == "" {
		artist = "未知歌手"
	}
	title := strings.TrimSpace(tr.Name)
	if title == "" {
		title = "未知歌曲"
	}
	album := strings.TrimSpace(tr.Album.Name)
	if album == "" {
		album = "未知专辑"
	}
	num := func(n netease.Num) string {
		if n <= 0 {
			return ""
		}
		return fmt.Sprintf("%02d", int(n))
	}
	r := strings.NewReplacer(
		"{title}", clean(title), "{artist}", clean(artist), "{album}", clean(album),
		"{track}", num(tr.No), "{disc}", num(tr.Cd),
	)
	out := r.Replace(tmpl)
	if out == tmpl && !strings.Contains(tmpl, "{") {
		// Words of its own, a folder named so: kept, cleaned.
		out = clean(out)
	}
	return tidy(out)
}

// tidy takes off what an empty field leaves at either end, as "- " where
// there was no number, and what Windows refuses at the end of a name.
func tidy(s string) string {
	for {
		t := strings.Trim(s, " ._")
		t = strings.TrimPrefix(t, "- ")
		t = strings.TrimSuffix(t, " -")
		t = strings.Trim(t, " ._-")
		if t == s {
			break
		}
		s = t
	}
	switch strings.ToUpper(s) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "LPT1", "LPT2", "LPT3":
		s += "_"
	}
	return s
}

// FetchAs is Fetch, the song put in dir as l lays it out.
func FetchAs(ctx context.Context, tr netease.Track, level, dir string, l Layout, progress Progress) (Item, error) {
	return fetch(ctx, tr, level, dir, l, progress)
}
