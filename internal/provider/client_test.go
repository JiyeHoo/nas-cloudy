package provider

import (
	"net/http"
	"strings"
	"testing"
)

func TestQRCredentialsStayInServerJar(t *testing.T) {
	body, set, err := qrReply([]byte(`{"code":803,"cookie":"MUSIC_U=login-body; __csrf=csrf-body; Path=/; HttpOnly","nickname":"fixture"}`), []*http.Cookie{{Name: "MUSIC_U", Value: "newer-header"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "login-body") || strings.Contains(string(body), "csrf-body") || !strings.Contains(string(body), `"code":803`) {
		t.Fatal("unexpected browser QR response")
	}
	values := map[string]string{}
	for _, c := range set {
		values[c.Name] = c.Value
	}
	if len(values) != 2 || values["MUSIC_U"] != "newer-header" || values["__csrf"] != "csrf-body" {
		t.Fatal("incorrect QR cookie precedence")
	}
}
