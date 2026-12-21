package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"nas-cloudy/internal/provider"
)

// Merge only cookies unchanged since the request. Two simultaneous API calls
// can renew different values, or return an old value after a newer rotation.
func mergeSessionCookies(s *credential, before credential, set []*http.Cookie) bool {
	accepted := make([]*http.Cookie, 0, len(set))
	for _, c := range set {
		if s.Values[c.Name] == before.Values[c.Name] {
			accepted = append(accepted, c)
		}
	}
	return s.accept(accepted)
}

func (a *MusicAPI) callSession(r *http.Request, op provider.Request, s credential) (json.RawMessage, error) {
	raw, set, err := a.callProvider(r.Context(), op, s.cookies(), a.device)
	if changed := a.checkAccount(s.Generation); changed != nil {
		return nil, changed
	}
	if err != nil {
		return nil, err
	}
	if len(set) == 0 {
		return raw, nil
	}
	cur, err := a.updateSession(s.Generation, func(cur *credential) bool {
		return mergeSessionCookies(cur, s, set)
	})
	if err == nil && cur.Generation != s.Generation {
		return nil, changedAccount{cur.Generation}
	}
	return raw, err
}

func accountResult(w http.ResponseWriter, p *cloudProfile) {
	musicJSON(w, http.StatusOK, map[string]any{"code": 200, "profile": p})
}

func (a *MusicAPI) account(w http.ResponseWriter, r *http.Request, s credential) {
	// New tabs and reloads can reuse a recently verified profile directly.
	if s.Profile != nil && time.Since(s.VerifiedAt) < time.Hour {
		accountResult(w, s.Profile)
		return
	}
	raw, set, upstreamErr := a.callProvider(r.Context(), provider.Request{Mode: "get", Path: accountPath}, s.cookies(), a.device)
	var reply struct {
		Code    int
		Profile json.RawMessage
	}
	var profile cloudProfile
	valid, expired := false, errors.Is(upstreamErr, provider.ErrUnauthorized)
	if upstreamErr == nil && json.Unmarshal(raw, &reply) == nil {
		expired = reply.Code == 301 || (reply.Code == 200 && string(reply.Profile) == "null")
		valid = reply.Code == 200 && json.Unmarshal(reply.Profile, &profile) == nil && profile.UserID > 0
	}
	cur, err := a.updateSession(s.Generation, func(cur *credential) bool {
		if cur.Values["MUSIC_U"] != s.Values["MUSIC_U"] {
			return false
		}
		if expired {
			*cur = credential{Generation: randomToken()}
			return true
		}
		changed := mergeSessionCookies(cur, s, set)
		if valid {
			cur.Profile = &profile
			cur.VerifiedAt = time.Now()
			return true
		}
		return changed
	})
	if err != nil {
		a.accountError(w, err, 500, "无法保存登录状态")
		return
	}
	// A temporary upstream failure does not invalidate a previously verified
	// identity. Its cached profile is used until NetEase can be reached again.
	if cur.Profile != nil || cur.Values["MUSIC_U"] == "" {
		accountResult(w, cur.Profile)
		return
	}
	musicError(w, 502, "暂时无法读取网易云账号信息")
}
