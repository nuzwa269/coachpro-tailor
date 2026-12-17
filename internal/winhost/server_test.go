package winhost

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

func TestServer(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("<p>hi</p>")}}
	s, err := Serve(files, func(m, p string) string { return `{"ok":true,"data":"` + m + `"}` })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	get := func(method, path, tok, host string) (int, string) {
		req, _ := http.NewRequest(method, s.URL+strings.TrimPrefix(path, "/"), strings.NewReader("{}"))
		if tok != "" {
			req.Header.Set("X-CP-Token", tok)
		}
		if host != "" {
			req.Host = host
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		return res.StatusCode, string(b)
	}
	if c, b := get("GET", "/", "", ""); c != 200 || !strings.Contains(b, "hi") {
		t.Fatal("index", c, b)
	}
	if c, _ := get("POST", "/api/app.info", "", ""); c != 403 {
		t.Fatal("no token allowed", c)
	}
	if c, _ := get("POST", "/api/app.info", "wrong", ""); c != 403 {
		t.Fatal("wrong token allowed", c)
	}
	if c, b := get("POST", "/api/app.info", s.Token, ""); c != 200 || !strings.Contains(b, "app.info") {
		t.Fatal("token refused", c, b)
	}
	if c, _ := get("POST", "/api/app.info", s.Token, "evil.example:80"); c != 403 {
		t.Fatal("other host allowed", c)
	}
	if c, _ := get("GET", "/api/app.info", s.Token, ""); c != 405 {
		t.Fatal("GET api allowed", c)
	}
}
