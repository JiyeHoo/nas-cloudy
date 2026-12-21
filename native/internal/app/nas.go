package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
)

type nasStorage struct {
	Directory, Workspace, Reason string
	Available                    bool
	FreeBytes                    int64
}

func init() {
	mygo.App.SetPath(mygo.PathUserData, "/prefs")
	mygo.App.SetPath(mygo.PathCache, "/cache")
	mygo.App.SetPath(mygo.PathLogs, "/tmp")
}

func nasRequest(ctx context.Context, method, endpoint string, body, result any) error {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, os.Getenv("CLOUDY_BASE")+endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		var failure struct{ Error string }
		if json.NewDecoder(resp.Body).Decode(&failure) == nil && failure.Error != "" {
			return errors.New(failure.Error)
		}
		return fmt.Errorf("NAS 请求失败（%d）", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(result)
}

func (a *app) nasSettings(method string, body any) {
	if a.dl.settingBusy {
		return
	}
	a.dl.settingBusy = true
	go func() {
		var s nasStorage
		err := nasRequest(context.Background(), method, "api/settings", body, &s)
		a.post(func() {
			a.dl.settingBusy = false
			if err != nil {
				a.toast = err.Error()
				if a.dl.nas.Directory == "" {
					a.dl.nas.Reason = err.Error()
				}
				return
			}
			a.dl.nas = s
			a.dl.pathDraft = s.Directory
			if method == "PATCH" {
				a.toast = "下载位置已保存"
				a.loadDownloads(true)
			}
		})
	}()
}

func (a *app) nasFolderRow(k *settingsKit) {
	s := a.dl.nas
	k.row("机械硬盘工作区", s.Workspace, func() {
		value := s.Workspace
		if value == "" {
			value = "正在读取…"
		}
		v := ui.Text(k.c, value).FontSize(12).TextColor(k.ink.muted).Shrink(1).MinWidth(0)
		if !phoneBrowser(k.c) {
			v.SingleLine()
		}
	})
	if !s.Available {
		if s.Reason != "" {
			k.block("硬盘状态", func() { ui.Text(k.c, s.Reason).FontSize(13).Padding(10, 16) })
		}
		return
	}
	k.row("下载子目录", "工作区内的相对路径，例如 音乐/下载", func() {
		ui.Row(k.c.Key("nas-folder")).Shrink(1).MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.TextInputBase(k.c.Key("path"), &a.dl.pathDraft).Width(155).Shrink(1).MinWidth(0).Height(36).Label("下载子目录").Placeholder("音乐")
			if k.button("save-directory", "保存", nil, a.dl.settingBusy || s.Directory == a.dl.pathDraft, false).Clicked() {
				a.nasSettings("PATCH", map[string]string{"directory": a.dl.pathDraft})
			}
		})
	})
	k.row("硬盘可用空间", path.Join(s.Workspace, s.Directory), func() {
		ui.Text(k.c, sizeText(s.FreeBytes)).FontSize(13)
	})
}

func (a *app) nasTracks(scan bool) {
	if a.dl.listBusy || (a.dl.loaded && !scan) {
		return
	}
	a.dl.listBusy = true
	scanGen := a.dl.scanGen
	go func() {
		var list struct {
			Items []struct {
				Name, Path, Artist, Album, CoverURL string
				Size, SongID, DurationMs            int64
				Track, Disc                         int
				Downloaded                          bool
			}
			Reason    string
			Truncated bool
		}
		err := nasRequest(context.Background(), "GET", "api/local", nil, &list)
		var items []download.Item
		var all []netease.Track
		for _, f := range list.Items {
			id := f.SongID
			if id == 0 {
				id = downloadFileID(f.Path)
			}
			tr := netease.Track{ID: id, Name: f.Name, Duration: f.DurationMs, No: netease.Num(f.Track), Cd: netease.Num(f.Disc), Album: netease.Album{Name: f.Album}}
			if f.Artist != "" {
				tr.Artists = []netease.Artist{{Name: f.Artist}}
			}
			if f.CoverURL != "" {
				tr.Album.PicURL = os.Getenv("CLOUDY_BASE") + strings.TrimPrefix(f.CoverURL, "./")
			}
			tr.LocalPath = "nas-file:" + f.Path
			all = append(all, tr)
			if f.Downloaded {
				items = append(items, download.Item{Track: tr, Path: tr.LocalPath, Size: f.Size})
			}
		}
		a.post(func() {
			a.dl.listBusy = false
			if scanGen != a.dl.scanGen {
				a.nasTracks(true)
				return
			}
			a.dl.loaded = true
			if err != nil {
				a.dl.err = err.Error()
				return
			}
			a.dl.items, a.dl.allNAS, a.dl.err = items, all, list.Reason
			if list.Truncated {
				a.toast = "曲库较大，仅显示扫描范围内的前 5000 首"
			}
			a.noteDownloads()
		})
	}()
}

func (a *app) nasDownload() {
	q := &a.dl.queue
	tr, ok := q.next()
	if !ok {
		return
	}
	layout := a.downloadLayout()
	body := map[string]any{"id": tr.ID, "quality": a.downloadLevel(), "folder": layout.Folder, "name": layout.Name, "album": tr.Album.Name, "track": int(tr.No), "disc": int(tr.Cd), "duration": tr.Duration}
	q.run(tr, a.post, a.postQuiet(a.downloadProgressShown), func(ctx context.Context, progress func(int64, int64)) func() {
		saved, err := streamNASDownload(ctx, body, progress)
		return func() {
			q.finish()
			if err != nil {
				q.fail(tr, err.Error())
				a.toast = err.Error()
			} else {
				a.toast = "已保存到 " + saved
				a.loadDownloads(true)
			}
			a.pumpDownload()
			a.saveDownloadQueue()
		}
	})
}

func (a *app) nasLocalPage(c *ui.Context) {
	a.loadDownloads(false)
	if !a.dl.loaded {
		a.centered(c, "正在读取机械硬盘…", nil)
		return
	}
	all := a.dl.allNAS
	if len(all) == 0 {
		msg := a.dl.err
		if msg == "" {
			msg = "把音乐文件放入授权的机械硬盘工作区后，点此重新扫描。"
		}
		a.centered(c, msg, func() { a.loadDownloads(true) })
		return
	}
	a.toolRows(c, all, true, func(c *ui.Context) {
		a.listHeader(c, listHead{kind: "本地", title: "本地音乐", meta: fmt.Sprintf("机械硬盘 · %d 首", len(all)), tracks: all,
			more: func() [][]menuAction {
				return [][]menuAction{{{label: "重新扫描", icon: iconReload, do: func() { a.loadDownloads(true) }}}}
			}})
	})
}

func localFileActions(tr *netease.Track) [][]menuAction {
	return [][]menuAction{{{label: "复制歌名", icon: iconCopy, do: func() { copyText(tr.Name) }},
		{label: "复制工作区内的路径", icon: iconFolder, do: func() { copyText(strings.TrimPrefix(tr.LocalPath, "nas-file:")) }}}}
}

// streamNASDownload forwards the server's bytes-to-disk counters to the same
// queue display used by native Cloudy. A completed record commits the download.
func streamNASDownload(ctx context.Context, body any, progress func(int64, int64)) (string, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, os.Getenv("CLOUDY_BASE")+"api/download", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/x-ndjson")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	decoder := json.NewDecoder(resp.Body)
	for {
		var update struct {
			Type, Path, Error string
			Done, Total       int64
		}
		if err := decoder.Decode(&update); err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", fmt.Errorf("NAS 下载连接已断开，请检查硬盘后重试")
		}
		if update.Error != "" {
			return "", errors.New(update.Error)
		}
		if resp.StatusCode/100 != 2 {
			return "", fmt.Errorf("NAS 下载请求失败（%d）", resp.StatusCode)
		}
		switch update.Type {
		case "progress":
			progress(update.Done, update.Total)
		case "complete", "":
			if update.Path != "" {
				return update.Path, nil
			}
			fallthrough
		default:
			return "", errors.New("NAS 下载响应无效")
		}
	}
}
