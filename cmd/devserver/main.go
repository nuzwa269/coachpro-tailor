// devserver runs the app's screens in an ordinary browser for testing on
// Linux. It is not shipped. Usage: go run ./cmd/devserver -db /tmp/x.db
package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"coachpro/internal/api"
	"coachpro/internal/keygen"
	"coachpro/internal/license"
	"coachpro/web"
	kgweb "coachpro/web/keygen"
)

type fakeNative struct{}

func (fakeNative) SaveFile(title, name, filter, ext string, write func(string) error) (bool, error) {
	p := "/tmp/coachpro-dev-" + name
	return true, write(p)
}
func (fakeNative) OpenFile(title, filter, ext string) (string, error) {
	return os.Getenv("DEV_OPEN_" + ext), nil
}
func (fakeNative) PickFolder(string) (string, error) { return "/tmp", nil }
func (fakeNative) OpenURL(u string) error            { log.Println("open url:", u); return nil }

func main() {
	db := flag.String("db", "/tmp/coachpro-dev.db", "database path")
	addr := flag.String("addr", "127.0.0.1:8765", "listen address")
	pubHex := flag.String("pub", "", "public key hex (optional)")
	today := flag.String("today", "", "pretend today is YYYY-MM-DD")
	kg := flag.String("keygen", "", "serve the seller key maker using this folder instead of the shop app")
	flag.Parse()
	if *kg != "" {
		svc := keygen.NewService(*kg, fakeNative{})
		mux := http.NewServeMux()
		mux.Handle("/", http.FileServer(http.FS(kgweb.UI())))
		mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			io.WriteString(w, svc.CallJSON(r.URL.Path[len("/api/"):], string(b)))
		})
		log.Println("key maker on http://" + *addr)
		log.Fatal(http.ListenAndServe(*addr, mux))
	}
	var pub ed25519.PublicKey
	if *pubHex != "" {
		b, err := hex.DecodeString(*pubHex)
		if err != nil || len(b) != 32 {
			log.Fatal("bad -pub")
		}
		pub = b
	}
	machine := license.MachineCode()
	a, err := api.Open(*db, pub, machine, fakeNative{}, nil)
	if err != nil {
		log.Fatal(err)
	}
	if *today != "" {
		t, err := time.ParseInLocation("2006-01-02", *today, time.Local)
		if err != nil {
			log.Fatal(err)
		}
		off := time.Until(t.Add(12 * time.Hour))
		a.Now = func() time.Time { return time.Now().Add(off) }
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(web.Static())))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "post only", 405)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 30<<20))
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, a.CallJSON(r.URL.Path[len("/api/"):], string(b)))
	})
	log.Println("listening on http://" + *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
