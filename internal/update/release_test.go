package update

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, tt := range []struct {
		candidate, current string
		want               bool
	}{
		{"1.10.0", "1.9.9", true},
		{"1.2.0", "1.3.0-dev", false},
		{"1.3.0", "1.3.0-dev", true},
		{"1.3.0", "1.3.0", false},
		{"2.0.0", "1.99.99", true},
	} {
		got, err := newer(tt.candidate, tt.current)
		if err != nil || got != tt.want {
			t.Errorf("%+v: %v, %v", tt, got, err)
		}
	}
	for _, s := range []string{"1.2", "1.2.3-beta", "01.2.3", "1.2.3/../x", "v2.0.0"} {
		if _, err := newer(s, "1.0.0"); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestReleaseMetadata(t *testing.T) {
	const sum = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	body := fmt.Sprintf(`{"tag_name":"v1.3.0","assets":[{"name":"GoOrb.exe","state":"uploaded","size":3,"digest":"sha256:%s"}]}`, sum)
	r, err := parse([]byte(body), "1.2.0")
	if err != nil || r.Version != "1.3.0" || !r.valid([]byte("abc")) || r.valid([]byte("abd")) {
		t.Fatal(r, err)
	}
	for _, flag := range []string{"draft", "prerelease"} {
		got, err := parse([]byte(`{"`+flag+`":true,`+body[1:]), "1.2.0")
		if err != nil || got.Version != "" {
			t.Fatal(flag, got, err)
		}
	}
	for from, to := range map[string]string{
		"GoOrb.exe": "GoOrb.zip", "uploaded": "new", "sha256:": "", sum: "1234", `"size":3`: `"size":67108865`,
	} {
		if _, err := parse([]byte(strings.Replace(body, from, to, 1)), "1.2.0"); err == nil {
			t.Errorf("accepted %q", to)
		}
	}
}

func TestRedirect(t *testing.T) {
	origin, _ := http.NewRequest("GET", repository, nil)
	for url, allowed := range map[string]bool{
		"https://release-assets.githubusercontent.com/asset":             true,
		"https://release-assets.githubusercontent.com.example.org/asset": false,
		"http://objects.githubusercontent.com/asset":                     false,
		"https://user@objects.githubusercontent.com/asset":               false,
	} {
		req, _ := http.NewRequest("GET", url, nil)
		if (redirect(req, []*http.Request{origin}) == nil) != allowed {
			t.Error(url)
		}
	}
}
