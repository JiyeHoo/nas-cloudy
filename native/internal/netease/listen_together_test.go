package netease

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestParseTogetherLink(t *testing.T) {
	room, inviter, err := ParseTogetherLink("快来和我一起听 https://st.music.163.com/listen-together/share/?songId=5&roomId=ab-12&inviterId=42 （来自网易云音乐）")
	if err != nil || room != "ab-12" || inviter != 42 {
		t.Fatalf("got %q %d %v", room, inviter, err)
	}
	if _, _, err := ParseTogetherLink("https://st.music.163.com/listen-together/multishare/?roomId=1&inviterId=2"); !errors.Is(err, ErrTogetherMulti) {
		t.Fatalf("multishare: %v", err)
	}
	for _, bad := range []string{"", "https://music.163.com/?roomId=1&inviterId=2",
		"https://st.music.163.com/listen-together/share/?roomId=1", "https://st.music.163.com/listen-together/share/?roomId=a%20b&inviterId=2"} {
		if _, _, err := ParseTogetherLink(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	link := TogetherLink("ab-12", 42, 5)
	if room, inviter, err := ParseTogetherLink(link); err != nil || room != "ab-12" || inviter != 42 {
		t.Fatalf("own link %s: %q %d %v", link, room, inviter, err)
	}
}

func TestTogetherSnapshotDecodes(t *testing.T) {
	body := `{"playCommand":{"userId":"7","commandType":"GOTO","progress":1500,"playStatus":"PLAY",
		"formerSongId":"-1","targetSongId":"33","clientSeq":3,"serverSeq":1700000000000},
		"playlist":{"displayList":{"result":["33",44,{"songId":55}],"changed":true},
		"randomList":{"result":[44,"33"]},"playMode":"RANDOM","version":[{"userId":7,"version":2}]}}`
	var snap TogetherSnapshot
	if err := json.Unmarshal([]byte(body), &snap); err != nil {
		t.Fatal(err)
	}
	c := snap.Command
	if c == nil || c.UserID != 7 || c.TargetSongID != 33 || c.FormerSongID != 0 || c.ServerSeq != 1700000000000 {
		t.Fatalf("command %+v", c)
	}
	l := snap.List
	if l == nil || !reflect.DeepEqual(l.Display, []TogetherID{33, 44, 55}) || !reflect.DeepEqual(l.Random, []TogetherID{44, 33}) ||
		l.Mode != TogetherRandom || len(l.Versions) != 1 || l.Versions[0].Version != 2 {
		t.Fatalf("list %+v", l)
	}
	var empty TogetherSnapshot
	if err := json.Unmarshal([]byte(`{}`), &empty); err != nil || empty.Command != nil || empty.List != nil {
		t.Fatalf("empty %+v %v", empty, err)
	}
}

// A playing command's position runs on from when NetEase took it; a
// paused one stays where it was.
func TestTogetherCommandPosition(t *testing.T) {
	at := time.UnixMilli(1700000000000)
	c := TogetherCommand{Progress: 1500, PlayStatus: TogetherPlay, ServerSeq: at.UnixMilli()}
	if got := c.Position(at.Add(2 * time.Second)); got != 3500*time.Millisecond {
		t.Fatalf("playing: %s", got)
	}
	c.PlayStatus = TogetherPause
	if got := c.Position(at.Add(2 * time.Second)); got != 1500*time.Millisecond {
		t.Fatalf("paused: %s", got)
	}
}
