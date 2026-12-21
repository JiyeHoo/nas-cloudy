package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
)

// With NM_FRAMES set, saves the heads of the pages that list songs (本地,
// 下载, 云盘 and a playlist beside them) in both appearances and at two
// widths, to see that they are one design.
func TestListHeadFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	covers := make([]string, 3)
	tints := []color.RGBA{{70, 125, 190, 255}, {200, 110, 120, 255}, {110, 170, 120, 255}}
	for i, tint := range tints {
		img := image.NewRGBA(image.Rect(0, 0, 64, 64))
		for y := range 64 {
			for x := range 64 {
				img.SetRGBA(x, y, color.RGBA{
					R: uint8(int(tint.R) * (64 + x) / 128),
					G: uint8(int(tint.G) * (64 + y) / 128),
					B: uint8(int(tint.B) * (128 - x/2) / 128),
					A: 255,
				})
			}
		}
		covers[i] = filepath.Join(t.TempDir(), "cover"+strconv.Itoa(i)+".png")
		f, err := os.Create(covers[i])
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
	song := func(id int64, name, artist string, cover int, ms int64) netease.Track {
		return netease.Track{ID: id, Name: name, Artists: []netease.Artist{{Name: artist}},
			Album: netease.Album{Name: "专辑 " + strconv.Itoa(cover+1), PicURL: covers[cover]}, Duration: ms}
	}
	songs := []netease.Track{
		song(1, "晴天", "测试歌手", 0, 269000),
		song(2, "夜曲", "测试歌手", 1, 226000),
		song(3, "江南", "另一个歌手", 2, 258000),
		song(4, "起风了", "第三位歌手", 0, 325000),
	}
	pages := []struct {
		name string
		set  func(a *app)
	}{
		{"local", func(a *app) {
			a.settings.LocalFolders = []string{filepath.Join("D:", "Music"), filepath.Join("E:", "无损")}
			a.lib.loaded = true
			var items []download.Item
			for i, tr := range songs {
				items = append(items, download.Item{Track: tr, Path: filepath.Join("D:", "Music", tr.Name+".flac"), Size: 30_000_000, At: time.Now().Add(-time.Duration(i) * time.Hour)})
			}
			a.setLibrary(items)
			a.open(route{page: pageLocal})
		}},
		{"downloads", func(a *app) {
			a.settings.DownloadFolder = filepath.Join("C:", "Users", "26065", "Music", "Cloudy Downloads")
			a.dl.loaded = true
			for i, tr := range songs {
				a.dl.items = append(a.dl.items, download.Item{Track: tr, Path: filepath.Join("C:", "Music", tr.Name+".mp3"), Size: 8_400_000, At: time.Now().Add(-time.Duration(i) * time.Hour)})
			}
			next := songs[3]
			a.dl.queue.running = &next
			a.dl.queue.done, a.dl.queue.size = 3_100_000, 8_900_000
			a.dl.queue.waiting = []netease.Track{songs[0]}
			a.open(route{page: pageDownloads})
		}},
		{"cloud", func(a *app) {
			a.profile = &netease.Profile{UserID: 1, Nickname: "测试用户"}
			var drive []netease.Track
			for _, tr := range songs {
				tr.Privilege = &netease.Privilege{ID: tr.ID, Pl: 320000, Cs: true}
				drive = append(drive, tr)
			}
			a.cloud.drive = &netease.CloudDrive{Songs: drive, Used: 238 << 20, Max: 60 << 30}
			a.open(route{page: pageCloud})
		}},
		{"playlist", func(a *app) {
			pl := &netease.Playlist{ID: 77, Name: "测试用户喜欢的音乐", SpecialType: 5, PlayCount: 9347, SubscribedCount: 1,
				CoverURL: covers[0], Tracks: songs, TrackCount: len(songs)}
			pl.Creator.UserID, pl.Creator.Nickname = 1, "测试用户"
			a.profile = &netease.Profile{UserID: 1, Nickname: "测试用户"}
			a.mine = []netease.Playlist{*pl}
			a.playlists[pl.ID] = pl
			a.open(route{page: pagePlaylist, id: pl.ID})
		}},
	}
	for _, pg := range pages {
		for _, dark := range []bool{false, true} {
			appearance := "light"
			if dark {
				appearance = "dark"
			}
			for _, width := range []int{1180, 880} {
				a := newTestApp()
				a.settings = defaultSettings()
				for i, c := range covers {
					img, _ := os.Open(c)
					decoded, _ := png.Decode(img)
					img.Close()
					a.art.add(c, &artwork{bmp: ui.NewBitmap(decoded), tint: ui.RGB(tints[i].R, tints[i].G, tints[i].B), used: time.Now(), size: 1})
				}
				pg.set(a)
				tt := ui.NewTester(a.view, width, 640)
				tt.SetDark(dark)
				tt.Advance(time.Second)
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
				f, err := os.Create(filepath.Join(dir, pg.name+"-"+appearance+"-"+strconv.Itoa(width)+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, tt.Image()); err != nil {
					f.Close()
					t.Fatal(err)
				}
				f.Close()
			}
		}
	}
}
