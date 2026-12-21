package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
)

// NetEase has taken back hearts given here hours after it took them, with
// nothing said (#81). The hearts of the last days are kept in
// hearts-made.json in the user data directory, and one no longer among the
// liked songs goes into the log, with how long it lasted. One taken away on
// another device looks the same.

const (
	heartsKept  = 7 * 24 * time.Hour
	heartSettle = time.Minute // the liked songs may answer from before
)

type madeHeart struct {
	User int64 `json:"user"`
	Song int64 `json:"song"`
	At   int64 `json:"at"` // seconds
}

var heartsPath = func() (string, error) {
	if !mygo.App.IsReady() {
		return "", errors.New("the app is not running")
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "hearts-made.json"), nil
}

func (a *app) loadHearts() []madeHeart {
	if a.hearts == nil {
		a.hearts = []madeHeart{}
		if path, err := heartsPath(); err == nil {
			if b, err := os.ReadFile(path); err == nil {
				if json.Unmarshal(b, &a.hearts) != nil || a.hearts == nil {
					a.hearts = []madeHeart{}
				}
			}
		}
	}
	return a.hearts
}

func (a *app) saveHearts(hearts []madeHeart) {
	a.hearts = hearts
	path, err := heartsPath()
	if err != nil {
		return
	}
	if b, err := json.Marshal(hearts); err == nil {
		writeFileAtomic(path, b, 0o600)
	}
}

// heartMade notes a heart NetEase took, or took away as asked here.
func (a *app) heartMade(song int64, like bool, now time.Time) {
	if a.profile == nil {
		return
	}
	user := a.profile.UserID
	kept := []madeHeart{}
	for _, h := range a.loadHearts() {
		if (h.User != user || h.Song != song) && now.Sub(time.Unix(h.At, 0)) < heartsKept {
			kept = append(kept, h)
		}
	}
	if like {
		kept = append(kept, madeHeart{user, song, now.Unix()})
	}
	a.saveHearts(kept)
}

// heartsGone looks for the hearts made here among the liked songs NetEase
// answered with, and returns those that are gone, which it says once.
func (a *app) heartsGone(liked map[int64]bool, now time.Time) []madeHeart {
	if a.profile == nil {
		return nil
	}
	var gone []madeHeart
	kept := []madeHeart{}
	for _, h := range a.loadHearts() {
		age := now.Sub(time.Unix(h.At, 0))
		if h.User == a.profile.UserID && !liked[h.Song] && age >= heartSettle {
			gone = append(gone, h)
			netease.DiagNote("LIKE gone: song %d, liked here %s ago", h.Song, age.Round(time.Minute))
			continue
		}
		kept = append(kept, h)
	}
	if len(gone) > 0 {
		a.saveHearts(kept)
	}
	return gone
}
