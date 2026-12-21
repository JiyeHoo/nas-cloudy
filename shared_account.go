package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var errAccountChanged = errors.New("NAS 上的网易云账号已切换，请重新操作")

type changedAccount struct{ revision string }

func (e changedAccount) Error() string { return errAccountChanged.Error() }
func (e changedAccount) Unwrap() error { return errAccountChanged }

func (a *MusicAPI) checkAccount(expected string) error {
	a.sessions.Lock()
	defer a.sessions.Unlock()
	if expected != "" && expected != a.saved.Generation {
		return changedAccount{a.saved.Generation}
	}
	return nil
}

func (s credential) clone() credential {
	s.Values = maps.Clone(s.Values)
	if s.Profile != nil {
		p := *s.Profile
		s.Profile = &p
	}
	return s
}

func (a *MusicAPI) current() credential {
	a.sessions.Lock()
	defer a.sessions.Unlock()
	return a.saved.clone()
}

// Capture the account at request entry. An account change while waiting for
// NetEase must not let a stale login, logout or response overwrite its successor.
type accountContextKey struct{}

func (a *MusicAPI) forCurrentAccount(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s := a.current()
		if rev := r.Header.Get(revisionHeader); rev != "" && rev != s.Generation {
			w.Header().Set(revisionHeader, s.Generation)
			musicError(w, 409, errAccountChanged.Error())
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), accountContextKey{}, s)))
	}
}
func (a *MusicAPI) requestAccount(r *http.Request) credential {
	return r.Context().Value(accountContextKey{}).(credential)
}

// account.json is authoritative even when signed out, so legacy browser
// cookies or a restart cannot bring a previous login back.
func (a *MusicAPI) loadAccount() error {
	raw, err := os.ReadFile(filepath.Join(a.dir, "account.json"))
	if err == nil {
		if err = json.Unmarshal(raw, &a.saved); err != nil || !tokenFormat.MatchString(a.saved.Generation) {
			return errors.New("网易云账号配置损坏")
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	entries, err := os.ReadDir(a.dir)
	if err != nil {
		return err
	}
	var candidate credential
	var identity string
	conflict := false
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !tokenFormat.MatchString(name) || !entry.Type().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(a.dir, entry.Name()))
		if err != nil {
			return err
		}
		var old credential
		if err = json.Unmarshal(raw, &old); err != nil {
			// Old releases wrote browser records in-place; skip interrupted writes.
			continue
		}
		if old.Values["MUSIC_U"] == "" || !old.Until.After(time.Now()) {
			continue
		}
		id := "token:" + old.Values["MUSIC_U"]
		if old.Profile != nil && old.Profile.UserID > 0 {
			id = fmt.Sprintf("uid:%d", old.Profile.UserID)
		}
		if identity != "" && identity != id {
			conflict = true
			break
		}
		identity = id
		if old.Until.After(candidate.Until) {
			candidate = old
		}
	}
	if conflict {
		candidate = credential{}
	}
	candidate.Generation = randomToken()
	candidate.Until = time.Time{}
	return a.commitAccount(candidate)
}

// Caller holds the session mutex, except during initialization. Publish in
// memory only after a complete, private credential file has replaced the old.
func (a *MusicAPI) commitAccount(s credential) error {
	f, err := os.CreateTemp(a.dir, ".account-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(s); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), filepath.Join(a.dir, "account.json")); err != nil {
		return err
	}
	a.saved = s
	return nil
}

func (a *MusicAPI) updateSession(generation string, update func(*credential) bool) (credential, error) {
	a.sessions.Lock()
	defer a.sessions.Unlock()
	if a.saved.Generation != generation {
		return credential{}, changedAccount{a.saved.Generation}
	}
	s := a.saved.clone()
	if update(&s) {
		if s.Values["MUSIC_U"] == "" && a.saved.Values["MUSIC_U"] != "" {
			s = credential{Generation: randomToken()}
		}
		if err := a.commitAccount(s); err != nil {
			return credential{}, err
		}
	}
	return s, nil
}

func (a *MusicAPI) accountError(w http.ResponseWriter, err error, code int, message string) {
	if errors.Is(err, errAccountChanged) {
		w.Header().Set(revisionHeader, a.current().Generation)
		musicError(w, http.StatusConflict, err.Error())
		return
	}
	musicError(w, code, message)
}

func (a *MusicAPI) replaceAccount(w http.ResponseWriter, r *http.Request, expected string, next credential) bool {
	next.Generation = randomToken()
	if next.Profile != nil {
		next.VerifiedAt = time.Now()
	}
	current, err := a.updateSession(expected, func(s *credential) bool { *s = next; return true })
	if err != nil {
		a.accountError(w, err, 500, "无法保存网易云账号")
		return false
	}
	w.Header().Set(revisionHeader, current.Generation)
	if namedToken(r, sessionCookie) != "" {
		a.cookie(w, r, sessionCookie, "", -1)
	}
	return true
}
