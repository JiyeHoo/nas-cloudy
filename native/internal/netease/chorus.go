package netease

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Chorus is where a song's chorus is, as NetEase marks it: from Start to
// End into the song.
type Chorus struct {
	Start, End time.Duration
}

// Choruses returns where the chorus is of each of the songs ids that
// NetEase knows it of (#94).
func Choruses(ids []int64) (map[int64]Chorus, error) {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	var res struct {
		Chorus []struct {
			ID        int64 `json:"id"`
			StartTime int64 `json:"startTime"`
			EndTime   int64 `json:"endTime"`
		} `json:"chorus"`
	}
	form := url.Values{"ids": {"[" + strings.Join(parts, ",") + "]"}}
	if err := post("/api/song/chorus", form, &res); err != nil {
		return nil, err
	}
	out := make(map[int64]Chorus, len(res.Chorus))
	for _, c := range res.Chorus {
		if c.EndTime > c.StartTime && c.StartTime >= 0 {
			out[c.ID] = Chorus{Start: time.Duration(c.StartTime) * time.Millisecond, End: time.Duration(c.EndTime) * time.Millisecond}
		}
	}
	return out, nil
}
