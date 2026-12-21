package netease

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// 一起听: NetEase's two-person rooms (耳机分你一半), as its own clients
// speak them. Nothing is pushed to a third party: a member asks for the
// room's state (TogetherSync) every second or two, and keeps the room alive
// with TogetherHeartbeat at the pace it answers.

// TogetherID is an id NetEase sends as a number or as a string.
type TogetherID int64

func (n *TogetherID) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(bytes.TrimSpace(b)), `"`)
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		v = 0
	}
	*n = TogetherID(v)
	return nil
}

// TogetherUser is a member of a room.
type TogetherUser struct {
	UserID   TogetherID `json:"userId"`
	Nickname string     `json:"nickname"`
	Avatar   string     `json:"avatarUrl"`
}

// TogetherRoom is a room and who is in it.
type TogetherRoom struct {
	RoomID    string         `json:"roomId"`
	CreatorID TogetherID     `json:"creatorId"`
	Users     []TogetherUser `json:"roomUsers"`
}

// TogetherState is whether the account is in a room now, and which.
type TogetherState struct {
	InRoom bool         `json:"inRoom"`
	Room   TogetherRoom `json:"roomInfo"`
	Status string       `json:"status"`
}

// TogetherJoinable is what NetEase says of joining a room.
type TogetherJoinable struct {
	Joinable bool   `json:"joinable"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	Text     string `json:"copywriting"`
}

// Commands a member sends of what plays: GOTO another song (NEXT when the
// official apps go to the next one), PLAY, PAUSE, or PROGRESS for a seek.
// Play statuses are PLAY and PAUSE.
const (
	TogetherGoto     = "GOTO"
	TogetherNext     = "NEXT"
	TogetherPlay     = "PLAY"
	TogetherPause    = "PAUSE"
	TogetherProgress = "PROGRESS"
)

// Play modes of the room's list.
const (
	TogetherOrderLoop  = "ORDER_LOOP"
	TogetherSingleLoop = "SINGLE_LOOP"
	TogetherRandom     = "RANDOM"
)

// TogetherCommand is the last thing a member did to what plays. ServerSeq
// is when NetEase took it, in Unix milliseconds by NetEase's clock (some
// seconds off this machine's): Progress was the position then. It is 0 on
// the command a room starts with.
type TogetherCommand struct {
	UserID       TogetherID `json:"userId"`
	CommandType  string     `json:"commandType"`
	Progress     int64      `json:"progress"`
	PlayStatus   string     `json:"playStatus"`
	FormerSongID TogetherID `json:"formerSongId"`
	TargetSongID TogetherID `json:"targetSongId"`
	ClientSeq    int64      `json:"clientSeq"`
	ServerSeq    int64      `json:"serverSeq"`
}

// Position is where the command's song is at serverNow, NetEase's time.
func (c TogetherCommand) Position(serverNow time.Time) time.Duration {
	pos := time.Duration(max(c.Progress, 0)) * time.Millisecond
	if c.PlayStatus == TogetherPlay && c.ServerSeq > 0 {
		if since := serverNow.Sub(time.UnixMilli(c.ServerSeq)); since > 0 && since < 10*time.Minute {
			pos += since
		}
	}
	return pos
}

// TogetherVersion is how many times a member has changed the room's list.
type TogetherVersion struct {
	UserID  TogetherID `json:"userId"`
	Version int64      `json:"version"`
}

// TogetherList is the room's shared list.
type TogetherList struct {
	Display  []TogetherID
	Random   []TogetherID
	Mode     string
	Versions []TogetherVersion
}

func (l *TogetherList) UnmarshalJSON(b []byte) error {
	var raw struct {
		Display  json.RawMessage   `json:"displayList"`
		Random   json.RawMessage   `json:"randomList"`
		Mode     string            `json:"playMode"`
		Versions []TogetherVersion `json:"version"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*l = TogetherList{Display: togetherIDs(raw.Display), Random: togetherIDs(raw.Random),
		Mode: raw.Mode, Versions: raw.Versions}
	return nil
}

// togetherIDs reads a list of songs as NetEase sends it: ids, songs with an
// id, or either under "result".
func togetherIDs(b json.RawMessage) []TogetherID {
	var wrapped struct {
		Result json.RawMessage `json:"result"`
	}
	if json.Unmarshal(b, &wrapped) == nil && wrapped.Result != nil {
		b = wrapped.Result
	}
	var items []json.RawMessage
	if json.Unmarshal(b, &items) != nil {
		return nil
	}
	var ids []TogetherID
	for _, it := range items {
		var id TogetherID
		if json.Unmarshal(it, &id) != nil || id == 0 {
			var song struct {
				SongID TogetherID `json:"songId"`
				ID     TogetherID `json:"id"`
			}
			if json.Unmarshal(it, &song) == nil {
				id = max(song.SongID, song.ID)
			}
		}
		if id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// TogetherSnapshot is a room as it stands: the last command and the list,
// either missing before anybody did anything.
type TogetherSnapshot struct {
	Command *TogetherCommand `json:"playCommand"`
	List    *TogetherList    `json:"playlist"`
}

// TogetherError is NetEase refusing a room call.
type TogetherError struct {
	Path    string
	Code    int
	Message string
}

func (e *TogetherError) Error() string {
	return fmt.Sprintf("netease: %s: code %d %s", e.Path, e.Code, e.Message)
}

// Gone reports whether the room or the session is no more, so the room is
// to be left rather than asked again.
func (e *TogetherError) Gone() bool { return e.Code == 301 || e.Code == 488 }

// togetherTrace, when set, is given every room call's answer as it came.
var togetherTrace func(path string, data map[string]any, body []byte)

// togetherCall calls path with data, and decodes the "data" of an answer
// with code 200 into out, failing on any other or on data.success false.
func togetherCall(path string, data map[string]any, out any) error {
	sent := make(map[string]any, len(data))
	for k, v := range data {
		sent[k] = v
	}
	var body json.RawMessage
	if err := eapiPost(path, data, &body); err != nil {
		return err
	}
	if togetherTrace != nil {
		togetherTrace(path, sent, body)
	}
	var res struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Msg     string          `json:"msg"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return err
	}
	var failed struct {
		Success *bool  `json:"success"`
		Message string `json:"failedMessage"`
	}
	_ = json.Unmarshal(res.Data, &failed)
	if res.Code != 200 || (failed.Success != nil && !*failed.Success) {
		msg := res.Message
		if msg == "" {
			msg = res.Msg
		}
		if failed.Message != "" {
			msg = failed.Message
		}
		return &TogetherError{Path: path, Code: res.Code, Message: msg}
	}
	if out == nil || len(res.Data) == 0 || string(res.Data) == "null" {
		return nil
	}
	return json.Unmarshal(res.Data, out)
}

// TogetherStatus is whether the account is in a room now.
func TogetherStatus() (TogetherState, error) {
	var st TogetherState
	err := togetherCall("/api/listen/together/status/get", map[string]any{}, &st)
	return st, err
}

// TogetherCheck is whether a room can be joined.
func TogetherCheck(roomID string) (TogetherJoinable, error) {
	var j TogetherJoinable
	err := togetherCall("/api/listen/together/room/check", map[string]any{"roomId": roomID}, &j)
	return j, err
}

// TogetherCreate opens a room with the account in it.
func TogetherCreate() (TogetherRoom, error) {
	var res struct {
		Room TogetherRoom `json:"roomInfo"`
	}
	err := togetherCall("/api/listen/together/room/create", map[string]any{"refer": "songplay_more"}, &res)
	if err == nil && res.Room.RoomID == "" {
		err = errors.New("netease: room create: no room")
	}
	return res.Room, err
}

// TogetherAccept joins the room inviter asked the account to.
func TogetherAccept(roomID string, inviter int64) (TogetherRoom, error) {
	var res struct {
		Room TogetherRoom `json:"roomInfo"`
	}
	err := togetherCall("/api/listen/together/play/invitation/accept", map[string]any{
		"refer": "inbox_invite", "roomId": roomID, "inviterId": strconv.FormatInt(inviter, 10),
	}, &res)
	return res.Room, err
}

// TogetherSync is the room as it stands.
func TogetherSync(roomID string) (TogetherSnapshot, error) {
	var snap TogetherSnapshot
	err := togetherCall("/api/listen/together/sync/playlist/get", map[string]any{"roomId": roomID}, &snap)
	return snap, err
}

// TogetherBeat is NetEase's answer to a heartbeat: when it wants to hear
// again (0 when it does not say), and its clock as it answered.
type TogetherBeat struct {
	Next   time.Duration
	Server time.Time
}

// TogetherHeartbeat tells the room the account is still in it, with what it
// plays. Without it the room lapses, however often it is asked for.
func TogetherHeartbeat(roomID string, song int64, playing bool, progress time.Duration) (TogetherBeat, error) {
	status := TogetherPause
	if playing {
		status = TogetherPlay
	}
	var res struct {
		TimeSpan float64 `json:"timeSpan"`
		Time     int64   `json:"time"`
	}
	err := togetherCall("/api/listen/together/heartbeat", map[string]any{
		"roomId": roomID, "songId": strconv.FormatInt(song, 10),
		"playStatus": status, "progress": strconv.FormatInt(progress.Milliseconds(), 10),
	}, &res)
	beat := TogetherBeat{Next: time.Duration(res.TimeSpan * float64(time.Second))}
	if res.Time > 0 {
		beat.Server = time.UnixMilli(res.Time)
	}
	return beat, err
}

// TogetherReport is a command the account sends: to song, now at progress,
// playing or not, from the song former (0 for none), numbered seq.
type TogetherReport struct {
	Type     string
	Former   int64
	Song     int64
	Playing  bool
	Progress time.Duration
	Seq      int64
}

// TogetherSend sends a command to the room.
func TogetherSend(roomID string, r TogetherReport) error {
	status := TogetherPause
	if r.Playing {
		status = TogetherPlay
	}
	former := "-1"
	if r.Former > 0 {
		former = strconv.FormatInt(r.Former, 10)
	}
	info, err := json.Marshal(map[string]any{
		"commandType": r.Type, "progress": r.Progress.Milliseconds(), "playStatus": status,
		"formerSongId": former, "targetSongId": strconv.FormatInt(r.Song, 10), "clientSeq": r.Seq,
	})
	if err != nil {
		return err
	}
	return togetherCall("/api/listen/together/play/command/report",
		map[string]any{"roomId": roomID, "commandInfo": string(info)}, nil)
}

// TogetherReplace sets the room's list: display in the listed order,
// random in the shuffled one (display again unless mode is random), with
// versions, the account's own one up, as the members' versions.
func TogetherReplace(roomID string, display, random []int64, mode string, versions []TogetherVersion) error {
	ids := func(list []int64) []string {
		out := make([]string, len(list))
		for i, id := range list {
			out[i] = strconv.FormatInt(id, 10)
		}
		return out
	}
	if random == nil {
		random = display
	}
	vs := make([]map[string]any, len(versions))
	for i, v := range versions {
		vs[i] = map[string]any{"userId": int64(v.UserID), "version": v.Version}
	}
	param, err := json.Marshal(map[string]any{
		"commandType": "REPLACE", "version": vs, "anchorSongId": "", "anchorPosition": -1,
		"playMode": mode, "displayList": ids(display), "randomList": ids(random),
	})
	if err != nil {
		return err
	}
	return togetherCall("/api/listen/together/sync/list/command/report",
		map[string]any{"roomId": roomID, "playlistParam": string(param)}, nil)
}

// TogetherTotals is what NetEase counts of two listening together: songs
// and time in the room just left, and in all their rooms.
type TogetherTotals struct {
	Songs      int64 `json:"thisListenCount"`
	Seconds    int64 `json:"thisDuration"`
	AllSongs   int64 `json:"totalListenCount"`
	AllSeconds int64 `json:"totalDuration"`
}

// TogetherEnd leaves the room, which may end it, and returns what NetEase
// counted of it (zero when it says nothing).
func TogetherEnd(roomID string) (TogetherTotals, error) {
	var res struct {
		Share *TogetherTotals `json:"shareInfo"`
	}
	err := togetherCall("/api/listen/together/end/v2", map[string]any{"roomId": roomID}, &res)
	if res.Share == nil {
		return TogetherTotals{}, err
	}
	return *res.Share, err
}

// TogetherInvite asks user, by a private message from NetEase, to join.
func TogetherInvite(roomID string, user int64) error {
	var res struct {
		Result bool `json:"result"`
	}
	err := togetherCall("/api/listen/together/invite/message/send",
		map[string]any{"roomId": roomID, "acceptorId": strconv.FormatInt(user, 10)}, &res)
	if err == nil && !res.Result {
		err = errors.New("netease: listen together invite: not sent")
	}
	return err
}

// TogetherLink is the link that asks somebody into roomID, as NetEase's
// apps share it; song may be 0.
func TogetherLink(roomID string, inviter, song int64) string {
	q := url.Values{"roomId": {roomID}, "inviterId": {strconv.FormatInt(inviter, 10)}}
	if song > 0 {
		q.Set("songId", strconv.FormatInt(song, 10))
	}
	return "https://st.music.163.com/listen-together/share/?" + q.Encode()
}

// ErrTogetherMulti is ParseTogetherLink's error for a link to a room for
// more than two, which speaks another protocol.
var ErrTogetherMulti = errors.New("netease: link is to a room for more than two")

var togetherRoomID = regexp.MustCompile(`^[\w-]+$`)

// ParseTogetherLink finds the room and who asked in a shared link (the
// full st.music.163.com one, not the short one).
func ParseTogetherLink(text string) (roomID string, inviter int64, err error) {
	start := strings.Index(text, "http")
	if start < 0 {
		return "", 0, errors.New("netease: no link")
	}
	raw := text[start:]
	if end := strings.IndexAny(raw, " \t\r\n\"'<>"); end >= 0 {
		raw = raw[:end]
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", 0, err
	}
	if u.Host != "st.music.163.com" {
		return "", 0, fmt.Errorf("netease: not a listen together link: %s", u.Host)
	}
	if strings.Contains(u.Path, "/multishare") {
		return "", 0, ErrTogetherMulti
	}
	roomID = u.Query().Get("roomId")
	inviter, _ = strconv.ParseInt(u.Query().Get("inviterId"), 10, 64)
	if !togetherRoomID.MatchString(roomID) || inviter <= 0 {
		return "", 0, errors.New("netease: link names no room")
	}
	return roomID, inviter, nil
}
