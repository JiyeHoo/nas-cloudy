package netease

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// CloudDrive is the listener's music cloud drive: the songs they uploaded
// to NetEase, and how much of its space they take.
type CloudDrive struct {
	Songs []Track
	// Used and Max are the bytes the songs take and may take.
	Used, Max int64
	// files is the drive's own file of each song, by the song's ID.
	files map[int64]cloudFile
}

// cloudFile is a file of the drive: the ID the drive knows it by, which a
// song matched to one of NetEase's may not share, and its size.
type cloudFile struct {
	id, size int64
}

// File returns the drive's ID of the song tr plays, and its size in bytes;
// 0 and 0 for a song not in the drive.
func (d *CloudDrive) File(tr Track) (id, size int64) {
	if d == nil {
		return 0, 0
	}
	f, ok := d.files[tr.ID]
	if !ok {
		return 0, 0
	}
	return f.id, f.size
}

// Remove takes the songs of ids, the drive's IDs, out of d as NetEase took
// them out of the drive, and their bytes from Used.
func (d *CloudDrive) Remove(ids []int64) {
	gone := make(map[int64]bool, len(ids))
	for _, id := range ids {
		gone[id] = true
	}
	keep := d.Songs[:0]
	for _, tr := range d.Songs {
		if f, ok := d.files[tr.ID]; ok && gone[f.id] {
			d.Used = max(0, d.Used-f.size)
			delete(d.files, tr.ID)
			continue
		}
		keep = append(keep, tr)
	}
	clear(d.Songs[len(keep):])
	d.Songs = keep
}

// CloudDelete deletes the files of ids, the drive's IDs (CloudDrive.File),
// from the listener's cloud drive, for good, and returns those it deleted.
func CloudDelete(ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	list := make([]string, len(ids))
	for i, id := range ids {
		list[i] = strconv.FormatInt(id, 10)
	}
	var res struct {
		Code    int     `json:"code"`
		Message string  `json:"message"`
		Msg     string  `json:"msg"`
		SuccIDs []int64 `json:"succIds"`
		FailIDs []int64 `json:"failIds"`
	}
	if err := cloudCall(context.Background(), "/api/cloud/del", map[string]any{"songIds": "[" + strings.Join(list, ",") + "]"}, &res); err != nil {
		return nil, err
	}
	if res.Code != 200 {
		return nil, fmt.Errorf("netease: cloud delete: code %d %s", res.Code, cmp.Or(res.Message, res.Msg))
	}
	if res.SuccIDs == nil && len(res.FailIDs) == 0 {
		// An answer naming neither: all of them went.
		return ids, nil
	}
	return res.SuccIDs, nil
}

// cloudPage is how many songs of the drive one request asks for.
const cloudPage = 200

// cloudItem is a song of the drive: the song NetEase matched it to, or its
// own when it matched none, and what the file says of it.
type cloudItem struct {
	Song     Track  `json:"simpleSong"`
	SongID   int64  `json:"songId"`
	SongName string `json:"songName"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	FileName string `json:"fileName"`
	FileSize int64  `json:"fileSize"`
}

// track is the drive's song as one to play: one the listener owns, and so
// plays whole whatever its rights, under the names of its file where
// NetEase knows none.
func (it cloudItem) track() Track {
	t := it.Song
	if t.ID == 0 {
		t.ID = it.SongID
	}
	if t.Name == "" {
		t.Name = it.SongName
	}
	if t.Name == "" {
		t.Name = it.FileName
	}
	if len(t.Artists) == 0 || t.Artists[0].Name == "" {
		if it.Artist != "" {
			t.Artists = []Artist{{Name: it.Artist}}
		}
	}
	if t.Album.Name == "" {
		t.Album.Name = it.Album
	}
	pl := 320000
	if t.Privilege != nil && t.Privilege.Pl > pl {
		pl = t.Privilege.Pl
	}
	t.Privilege = &Privilege{ID: t.ID, Pl: pl, Cs: true}
	return t
}

// CloudSongs returns the songs of the listener's cloud drive, those
// uploaded last first.
func CloudSongs() (*CloudDrive, error) {
	drive := &CloudDrive{}
	for offset := 0; ; offset += cloudPage {
		var res struct {
			Data    []cloudItem `json:"data"`
			Size    json.Number `json:"size"`
			MaxSize json.Number `json:"maxSize"`
			HasMore bool        `json:"hasMore"`
		}
		q := url.Values{"limit": {strconv.Itoa(cloudPage)}, "offset": {strconv.Itoa(offset)}}
		if err := get("/api/v1/cloud/get", q, &res); err != nil {
			return nil, err
		}
		drive.Used, _ = res.Size.Int64()
		drive.Max, _ = res.MaxSize.Int64()
		for _, it := range res.Data {
			t := it.track()
			drive.Songs = append(drive.Songs, t)
			if drive.files == nil {
				drive.files = map[int64]cloudFile{}
			}
			drive.files[t.ID] = cloudFile{id: cmp.Or(it.SongID, t.ID), size: it.FileSize}
		}
		if !res.HasMore || len(res.Data) == 0 {
			return drive, nil
		}
	}
}
