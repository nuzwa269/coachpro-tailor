package keygen

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"coachpro/internal/license"
)

func fakeExe() []byte {
	var b bytes.Buffer
	b.WriteString("MZ....some code....")
	b.Write(license.SlotStart)
	b.Write(make([]byte, 32))
	b.Write(license.SlotEnd)
	b.WriteString("....more....")
	return b.Bytes()
}

func TestKeyFileAndPatch(t *testing.T) {
	data, pub, err := NewKeyFile("long password 1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Unlock(data, "wrong password"); err != ErrPassword {
		t.Fatalf("wrong pw: %v", err)
	}
	priv, err := Unlock(data, "long password 1")
	if err != nil {
		t.Fatal(err)
	}
	rp, _ := ReadPublic(data)
	if !bytes.Equal(rp, pub) {
		t.Fatal("public key mismatch")
	}
	exe, err := PatchExe(fakeExe(), pub)
	if err != nil {
		t.Fatal(err)
	}
	k, _ := ExeKey(exe)
	if !bytes.Equal(k, pub) {
		t.Fatal("patched key")
	}
	if _, err := PatchExe(exe, pub); err != nil {
		t.Fatal("re-patch with same key should be fine")
	}
	_, pub2, _ := NewKeyFile("long password 2")
	if _, err := PatchExe(exe, pub2); err != ErrExePrepared {
		t.Fatalf("different key: %v", err)
	}
	dup := append(fakeExe(), fakeExe()...)
	if _, err := PatchExe(dup, pub); err != ErrExeMarker {
		t.Fatalf("two markers: %v", err)
	}
	s := &Sale{ShopName: "Al Noor", MachineCode: license.MachineCodeFrom("x", "y"), Type: license.TypeYearly}
	today := time.Date(2027, 3, 5, 12, 0, 0, 0, time.Local)
	if err := Issue(priv, s, today); err != nil {
		t.Fatal(err)
	}
	if s.Expires != "2028-03-04" {
		t.Fatalf("expiry %s", s.Expires)
	}
	if _, err := license.Verify(pub, s.Key, s.MachineCode); err != nil {
		t.Fatal(err)
	}
	r := Register{Path: filepath.Join(t.TempDir(), "sales.json")}
	if err := r.Add(*s); err != nil {
		t.Fatal(err)
	}
	all, _ := r.Load()
	csv, _ := r.CSV()
	if len(all) != 1 || !bytes.Contains(csv, []byte("Al Noor")) {
		t.Fatal("register")
	}
	if Message(*s) == "" {
		t.Fatal("message")
	}
}
