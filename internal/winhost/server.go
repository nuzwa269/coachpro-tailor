// Package winhost runs an embedded web UI in a desktop window: a private
// HTTP server on 127.0.0.1 serves the files and answers API calls that
// carry a per-launch secret token. The server part is plain Go so it can
// be tested on any system; the window part is Windows only.
package winhost

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// APIFunc answers one API call with a JSON text.
type APIFunc func(method, params string) string

// Server is the local web server of one window.
type Server struct {
	URL   string
	Token string
	host  string
	srv   *http.Server
}

// MaxBody is the largest API request accepted (photos, logos, backups).
const MaxBody = 30 << 20

const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Serve starts the server on a free local port.
func Serve(files fs.FS, api APIFunc) (*Server, error) {
	tok := make([]byte, 32)
	if _, err := rand.Read(tok); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{Token: hex.EncodeToString(tok), host: "127.0.0.1:" + strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)}
	s.URL = "http://" + s.host + "/"
	s.srv = &http.Server{Handler: s.handler(files, api), ReadHeaderTimeout: 5 * time.Second}
	go s.srv.Serve(ln)
	return s, nil
}

// Close stops the server.
func (s *Server) Close() { _ = s.srv.Close() }

func (s *Server) handler(files fs.FS, api APIFunc) http.Handler {
	static := http.FileServer(http.FS(files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only our own address: blocks other web pages that rename
		// themselves to 127.0.0.1 (DNS rebinding).
		if r.Host != s.host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Cache-Control", "no-store")
		hd.Set("Content-Security-Policy", csp)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			got := r.Header.Get("X-CP-Token")
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.Token)) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			body, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
			if err != nil || len(body) > MaxBody {
				http.Error(w, "too large", http.StatusRequestEntityTooLarge)
				return
			}
			hd.Set("Content-Type", "application/json; charset=utf-8")
			_, _ = io.WriteString(w, api(strings.TrimPrefix(r.URL.Path, "/api/"), string(body)))
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		static.ServeHTTP(w, r)
	})
}
