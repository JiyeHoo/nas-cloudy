package netease

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// TestTogetherLive drives a real 一起听 room with the installed app's
// session, one step per run, chosen by LT:
//
//	status                         is the account in a room
//	check   LT_ROOM                can the room be joined
//	create  [LT_SONG] [LT_SECONDS] open a room, heartbeat, print its link, watch
//	accept  LT_LINK [LT_SECONDS]   join from a link (short or full), watch
//	watch   [LT_ROOM] [LT_SECONDS] print the room's changes as they come
//	send    LT_TYPE LT_SONG [LT_PROGRESS ms] [LT_PAUSED]  send one command
//	replace LT_SONGS               set the shared list (ids, comma separated)
//	end     [LT_ROOM]              leave the room
//
// Every answer is printed as it came. Run with -v -timeout 0.
func TestTogetherLive(t *testing.T) {
	cmd := os.Getenv("LT")
	if cmd == "" {
		t.Skip("set LT to drive a listen together room")
	}
	secret, err := mygo.Secrets.Service(appIdentifier).Get(sessionSecret)
	if err != nil {
		t.Fatalf("session in the keychain: %v", err)
	}
	httpClient.Jar.SetCookies(siteURL, parseCookie(string(secret)))
	prof, err := Account()
	if err != nil || prof == nil {
		t.Fatalf("account: %v %v", prof, err)
	}
	me := prof.UserID
	say := func(format string, args ...any) {
		fmt.Printf("%s %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
	}
	say("account %d %s", me, prof.Nickname)
	quiet := false
	togetherTrace = func(path string, data map[string]any, body []byte) {
		if quiet {
			return
		}
		delete(data, "header")
		delete(data, "e_r")
		sent, _ := json.Marshal(data)
		say("%s %s\n    -> %s", path, sent, body)
	}

	room := os.Getenv("LT_ROOM")
	env := func(name string, def int64) int64 {
		v, err := strconv.ParseInt(os.Getenv(name), 10, 64)
		if err != nil {
			return def
		}
		return v
	}
	current := func() string {
		if room != "" {
			return room
		}
		st, err := TogetherStatus()
		if err != nil || !st.InRoom {
			t.Fatalf("not in a room: %v", err)
		}
		return st.Room.RoomID
	}

	switch cmd {
	case "status":
		if _, err := TogetherStatus(); err != nil {
			t.Fatal(err)
		}
	case "check":
		if _, err := TogetherCheck(room); err != nil {
			t.Fatal(err)
		}
	case "create":
		r, err := TogetherCreate()
		if err != nil {
			t.Fatal(err)
		}
		song := env("LT_SONG", 1868553) // any song both can play
		if _, err := TogetherHeartbeat(r.RoomID, song, false, 0); err != nil {
			say("heartbeat: %v", err)
		}
		say("LINK %s", TogetherLink(r.RoomID, me, song))
		watchTogether(t, r.RoomID, me, song, time.Duration(env("LT_SECONDS", 300))*time.Second, say, &quiet)
	case "accept":
		link := resolveTogetherLink(t, os.Getenv("LT_LINK"))
		say("link %s", link)
		id, inviter, err := ParseTogetherLink(link)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := TogetherCheck(id); err != nil {
			say("check: %v", err)
		}
		if _, err := TogetherAccept(id, inviter); err != nil {
			t.Fatal(err)
		}
		watchTogether(t, id, me, 0, time.Duration(env("LT_SECONDS", 300))*time.Second, say, &quiet)
	case "watch":
		watchTogether(t, current(), me, 0, time.Duration(env("LT_SECONDS", 300))*time.Second, say, &quiet)
	case "send":
		id := current()
		snap, _ := TogetherSync(id)
		r := TogetherReport{Type: os.Getenv("LT_TYPE"), Song: env("LT_SONG", 0),
			Progress: time.Duration(env("LT_PROGRESS", 0)) * time.Millisecond,
			Playing:  os.Getenv("LT_PAUSED") == "", Seq: time.Now().Unix()}
		if snap.Command != nil {
			r.Former = int64(snap.Command.TargetSongID)
			r.Seq = max(r.Seq, snap.Command.ClientSeq+1)
		}
		if err := TogetherSend(id, r); err != nil {
			t.Fatal(err)
		}
		if _, err := TogetherHeartbeat(id, r.Song, r.Playing, r.Progress); err != nil {
			say("heartbeat: %v", err)
		}
		TogetherSync(id)
	case "replace":
		id := current()
		var songs []int64
		for _, s := range strings.Split(os.Getenv("LT_SONGS"), ",") {
			if v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
				songs = append(songs, v)
			}
		}
		snap, _ := TogetherSync(id)
		var versions []TogetherVersion
		own := int64(0)
		if snap.List != nil {
			for _, v := range snap.List.Versions {
				if int64(v.UserID) == me {
					own = v.Version
				} else {
					versions = append(versions, v)
				}
			}
		}
		versions = append(versions, TogetherVersion{UserID: TogetherID(me), Version: own + 1})
		if err := TogetherReplace(id, songs, nil, TogetherOrderLoop, versions); err != nil {
			t.Fatal(err)
		}
		TogetherSync(id)
	case "end":
		if _, err := TogetherEnd(current()); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("no step %q", cmd)
	}
}

// watchTogether asks for the room every second for d, printing only what
// changed, and heartbeats at the pace NetEase asks for.
func watchTogether(t *testing.T, room string, me, song int64, d time.Duration, say func(string, ...any), quiet *bool) {
	*quiet = true
	defer func() { *quiet = false }()
	end := time.Now().Add(d)
	var lastSync, lastMembers string
	beat, nextBeat, nextStatus := 30*time.Second, time.Now().Add(5*time.Second), time.Now()
	playing, progress, skew := false, time.Duration(0), time.Duration(0)
	for time.Now().Before(end) {
		if time.Now().After(nextStatus) {
			st, err := TogetherStatus()
			if err != nil {
				say("status: %v", err)
			} else {
				var names []string
				for _, u := range st.Room.Users {
					names = append(names, fmt.Sprintf("%d %s", u.UserID, u.Nickname))
				}
				members := fmt.Sprintf("inRoom %v room %s status %q creator %d members [%s]",
					st.InRoom, st.Room.RoomID, st.Status, st.Room.CreatorID, strings.Join(names, ", "))
				if members != lastMembers {
					say("ROOM %s", members)
					lastMembers = members
				}
				if !st.InRoom {
					say("left the room")
					return
				}
			}
			nextStatus = time.Now().Add(3 * time.Second)
		}
		snap, err := TogetherSync(room)
		if err != nil {
			say("sync: %v", err)
			if e, ok := err.(*TogetherError); ok && e.Gone() {
				return
			}
		} else {
			b, _ := json.Marshal(snap)
			if s := string(b); s != lastSync {
				lastSync = s
				if c := snap.Command; c != nil {
					say("COMMAND by %d %s %s song %d (from %d) at %s, now %s, clientSeq %d serverSeq %d (%s ago, server %+v)",
						c.UserID, c.CommandType, c.PlayStatus, c.TargetSongID, c.FormerSongID,
						time.Duration(c.Progress)*time.Millisecond, c.Position(time.Now().Add(skew)).Round(time.Second),
						c.ClientSeq, c.ServerSeq, time.Since(time.UnixMilli(c.ServerSeq)).Round(time.Millisecond), skew.Round(time.Millisecond))
					song, playing, progress = int64(c.TargetSongID), c.PlayStatus == TogetherPlay, c.Position(time.Now().Add(skew))
				}
				if l := snap.List; l != nil {
					say("LIST mode %s versions %v display %v random %v", l.Mode, l.Versions, l.Display, l.Random)
				}
			}
		}
		if time.Now().After(nextBeat) && song > 0 {
			sent := time.Now()
			b, err := TogetherHeartbeat(room, song, playing, progress)
			next := b.Next
			if !b.Server.IsZero() {
				skew = b.Server.Sub(sent.Add(time.Since(sent) / 2))
			}
			if err != nil {
				say("heartbeat: %v", err)
			} else if next > 0 {
				if next != beat {
					say("heartbeat pace %s", next)
				}
				beat = next
			}
			nextBeat = time.Now().Add(beat)
		}
		time.Sleep(time.Second)
	}
}

// resolveTogetherLink follows a short link (163cn.tv and the like) to the
// st.music.163.com one it stands for.
func resolveTogetherLink(t *testing.T, text string) string {
	start := strings.Index(text, "http")
	if start < 0 {
		t.Fatalf("LT_LINK holds no link")
	}
	link := strings.Fields(text[start:])[0]
	for i := 0; i < 5 && !strings.Contains(link, "st.music.163.com"); i++ {
		c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := c.Get(link)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		next := res.Header.Get("Location")
		if next == "" {
			t.Fatalf("%s leads nowhere (%s)", link, res.Status)
		}
		link = next
	}
	return link
}
