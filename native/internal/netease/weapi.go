package netease

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The weapi is what the website itself calls. Songs put in playlists through
// the desktop client's eapi were answered with 200, and gone a day later
// (#161); the same songs put there through the weapi stayed.

// weapiPost calls path (as "/api/song/like") through the weapi with data, in
// the listener's session, and decodes the JSON it answers into out, whichever
// code that has.
func weapiPost(path string, data map[string]any, out any) error {
	if nas != nil {
		return nas.call(context.Background(), "weapi", path, nil, data, 0, out, false)
	}
	csrf := ""
	for _, c := range httpClient.Jar.Cookies(siteURL) {
		if c.Name == "__csrf" {
			csrf = c.Value
		}
	}
	data["csrf_token"] = csrf
	form, err := privateWEAPI(data)
	if err != nil {
		return err
	}
	u := apiBase + "/weapi/" + strings.TrimPrefix(path, "/api/") + "?" + url.Values{"csrf_token": {csrf}}.Encode()
	req, err := http.NewRequest("POST", u, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", apiBase+"/")
	req.Header.Set("Origin", apiBase)
	start := time.Now()
	res, err := httpClient.Do(req)
	if err != nil {
		diagReply("WEAPI", path, start, nil, nil, err)
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		diagReply("WEAPI", path, start, nil, nil, err)
		return err
	}
	var status apiError
	if err := json.Unmarshal(body, &status); err != nil {
		diagReply("WEAPI", path, start, res, nil, fmt.Errorf("http %d, not JSON: %q", res.StatusCode, diagPrefix(body)))
		return fmt.Errorf("netease: %s: %w", path, err)
	}
	diagReply("WEAPI", path, start, res, &status, nil)
	return json.Unmarshal(body, out)
}
