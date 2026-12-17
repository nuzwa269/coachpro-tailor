package keygen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coachpro/internal/license"
)

type fakeNative struct{ open, saved string }

func (f *fakeNative) SaveFile(title, name, filter, ext string, write func(string) error) (bool, error) {
	f.saved = filepath.Join(filepath.Dir(f.open), "out-"+name)
	return true, write(f.saved)
}
func (f *fakeNative) OpenFile(title, filter, ext string) (string, error) { return f.open, nil }

func TestService(t *testing.T) {
	dir := t.TempDir()
	n := &fakeNative{}
	s := NewService(filepath.Join(dir, "kg"), n)
	s.Now = func() time.Time { return time.Date(2027, 3, 5, 10, 0, 0, 0, time.Local) }
	call := func(m string, p any) map[string]any {
		b, _ := json.Marshal(p)
		var r map[string]any
		if err := json.Unmarshal([]byte(s.CallJSON(m, string(b))), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := call("issue", map[string]any{"sale": map[string]any{}}); r["ok"] == true {
		t.Fatal("issue without key")
	}
	if r := call("create", map[string]string{"password": "longpass1", "confirm": "nope"}); r["ok"] == true {
		t.Fatal("mismatch accepted")
	}
	if r := call("create", map[string]string{"password": "longpass1", "confirm": "longpass1"}); r["ok"] != true {
		t.Fatal(r)
	}
	call("lock", nil)
	if r := call("unlock", map[string]string{"password": "wrong-pass"}); r["ok"] == true {
		t.Fatal("wrong password")
	}
	if r := call("unlock", map[string]string{"password": "longpass1"}); r["ok"] != true {
		t.Fatal(r)
	}
	mc := license.MachineCodeFrom("x")
	r := call("issue", map[string]any{"sale": map[string]any{"shop_name": "Al Noor", "machine_code": strings.ToLower(mc), "type": "yearly", "amount": 5000}})
	if r["ok"] != true {
		t.Fatal(r)
	}
	key := r["data"].(map[string]any)["sale"].(map[string]any)["key"].(string)
	if !strings.Contains(r["data"].(map[string]any)["message"].(string), key) {
		t.Fatal("message lacks key")
	}
	pub, _ := s.public()
	if _, err := license.Verify(pub, key, mc); err != nil {
		t.Fatal(err)
	}
	if r := call("checkKey", map[string]string{"key": key}); r["ok"] != true {
		t.Fatal(r)
	}
	if r := call("sales", nil); len(r["data"].([]any)) != 1 {
		t.Fatal(r)
	}
	// prepare an "exe"
	exe := append([]byte("MZ...."), license.SlotStart...)
	exe = append(exe, make([]byte, 32)...)
	exe = append(exe, license.SlotEnd...)
	n.open = filepath.Join(dir, "CoachproTailor.exe")
	os.WriteFile(n.open, exe, 0o600)
	if r := call("prepareApp", nil); r["ok"] != true {
		t.Fatal(r)
	}
	out, _ := os.ReadFile(n.saved)
	if k, _ := ExeKey(out); string(k) != string(pub) {
		t.Fatal("not patched")
	}
	if r := call("exportCSV", nil); r["ok"] != true {
		t.Fatal(r)
	}
	if r := call("backupKey", nil); r["ok"] != true {
		t.Fatal(r)
	}
	if r := call("create", map[string]string{"password": "longpass1", "confirm": "longpass1"}); r["ok"] == true {
		t.Fatal("second key over the first")
	}
}
