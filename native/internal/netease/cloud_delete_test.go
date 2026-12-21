package netease

import (
	"context"
	"encoding/json"
	"testing"
)

// A song of the drive matched to one of NetEase's is deleted by the drive's
// own ID, and leaves the drive with its bytes (#75).
func TestCloudDelete(t *testing.T) {
	old := cloudCall
	defer func() { cloudCall = old }()
	var sent map[string]any
	cloudCall = func(ctx context.Context, path string, data map[string]any, out any) error {
		if path != "/api/cloud/del" {
			t.Fatalf("path %q", path)
		}
		sent = data
		return json.Unmarshal([]byte(`{"code":200,"succIds":[900],"failIds":[]}`), out)
	}
	items := []cloudItem{
		{Song: Track{ID: 186016, Name: "晴天"}, SongID: 900, FileSize: 10 << 20},
		{SongID: 901, SongName: "自己的歌", FileSize: 4 << 20},
	}
	d := &CloudDrive{Used: 14 << 20, files: map[int64]cloudFile{}}
	for _, it := range items {
		tr := it.track()
		d.Songs = append(d.Songs, tr)
		d.files[tr.ID] = cloudFile{id: it.SongID, size: it.FileSize}
	}
	id, size := d.File(d.Songs[0])
	if id != 900 || size != 10<<20 {
		t.Fatalf("file %d %d", id, size)
	}
	if id, _ := (*CloudDrive)(nil).File(d.Songs[0]); id != 0 {
		t.Fatal("a nil drive has a file")
	}
	done, err := CloudDelete([]int64{id})
	if err != nil || len(done) != 1 || done[0] != 900 {
		t.Fatalf("done %v, %v", done, err)
	}
	if sent["songIds"] != "[900]" {
		t.Fatalf("sent %v", sent)
	}
	d.Remove(done)
	if len(d.Songs) != 1 || d.Songs[0].ID != 901 || d.Used != 4<<20 {
		t.Fatalf("drive %+v, used %d", d.Songs, d.Used)
	}
}
