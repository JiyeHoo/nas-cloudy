package recognition

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	ncm "github.com/XiaoMengXinX/NeteaseCloudMusic-Audio-Recognize-Reverse"

	"netease-music-mygo/internal/netease"
)

// Result is a catalog track and where the captured clip starts in it, if known.
type Result struct {
	Track   netease.Track
	Start   *time.Duration
	HeardAt time.Time // when the clip began to sound, if it was heard just now
}

// Position is where the song is at now, if it has gone on playing since it
// was heard; where it was heard once it would have ended.
func (r Result) Position(now time.Time) (time.Duration, bool) {
	if r.Start == nil {
		return 0, false
	}
	at := *r.Start
	if !r.HeardAt.IsZero() && now.After(r.HeardAt) {
		if on := at + now.Sub(r.HeardAt); r.Track.Duration <= 0 || on < r.Track.Length() {
			return on, true
		}
	}
	return at, true
}

// Match computes the fingerprint locally and sends it to NetEase.
func Match(ctx context.Context, pcm []float32, rate int) ([]Result, error) {
	client := ncm.Client{} // all of it, at most 16 s
	response, err := client.RecognizePCM(ctx, pcm, rate, 0)
	if err != nil {
		return nil, err
	}
	return matches(response)
}

func matches(response *ncm.Response) ([]Result, error) {
	if response.Code != 200 {
		return nil, fmt.Errorf("NetEase audio match: code %d", response.Code)
	}
	var data struct {
		Result []struct {
			StartTime *int64 `json:"startTime"`
			Song      struct {
				ID        int64              `json:"id"`
				Name      string             `json:"name"`
				Artists   []netease.Artist   `json:"artists"`
				Album     netease.Album      `json:"album"`
				Duration  int64              `json:"duration"`
				Fee       int                `json:"fee"`
				Privilege *netease.Privilege `json:"privilege"`
			} `json:"song"`
		} `json:"result"`
	}
	if len(response.Data) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(response.Data, &data); err != nil {
		return nil, err
	}
	var results []Result
	seen := make(map[int64]bool)
	for _, result := range data.Result {
		song := result.Song
		if song.ID <= 0 || song.Name == "" || seen[song.ID] {
			continue
		}
		seen[song.ID] = true
		track := netease.Track{
			ID: song.ID, Name: song.Name, Artists: song.Artists, Album: song.Album,
			Duration: song.Duration, Fee: song.Fee, Privilege: song.Privilege,
		}
		match := Result{Track: track}
		if result.StartTime != nil {
			ms := max(0, *result.StartTime)
			if (track.Duration <= 0 || ms < track.Duration) && ms <= int64(math.MaxInt64/time.Millisecond) {
				start := time.Duration(ms) * time.Millisecond
				match.Start = &start
			}
		}
		results = append(results, match)
		if len(results) == 3 {
			break
		}
	}
	settleStarts(results)
	return results, nil
}

// startsApart is how far the candidates' positions may lie apart and still
// be believed.
const startsApart = 2 * time.Second

// settleStarts forgets the positions of candidates that disagree: NetEase
// now and then gives one candidate's to another (measured 2026-11-28), and
// a wrong one is worse than playing from the start.
func settleStarts(results []Result) {
	var lo, hi time.Duration
	n := 0
	for _, r := range results {
		if r.Start == nil {
			continue
		}
		if n == 0 || *r.Start < lo {
			lo = *r.Start
		}
		if n == 0 || *r.Start > hi {
			hi = *r.Start
		}
		n++
	}
	if n < 2 || hi-lo <= startsApart {
		return
	}
	for i := range results {
		results[i].Start = nil
	}
}
