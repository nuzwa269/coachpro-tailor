package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coachpro/internal/license"
	"coachpro/internal/store"
)

type testNative struct{ dir, open string }

func (n *testNative) SaveFile(title, name, filter, ext string, write func(string) error) (bool, error) {
	return true, write(filepath.Join(n.dir, name))
}
func (n *testNative) OpenFile(string, string, string) (string, error) { return n.open, nil }
func (n *testNative) PickFolder(string) (string, error)               { return n.dir, nil }
func (n *testNative) OpenURL(string) error                            { return nil }

type memMarker struct{ v string }

func (m *memMarker) Get() string  { return m.v }
func (m *memMarker) Set(v string) { m.v = v }

type harness struct {
	t   *testing.T
	a   *App
	now time.Time
	pub ed25519.PublicKey
	key ed25519.PrivateKey
	n   *testNative
}

func newHarness(t *testing.T) *harness {
	dir := t.TempDir()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	h := &harness{t: t, now: time.Date(2027, 1, 10, 11, 0, 0, 0, time.Local), pub: pub, key: priv, n: &testNative{dir: dir}}
	a, err := Open(filepath.Join(dir, "shop.db"), pub, "ABCD-EFGH-JKLM-NPQR", h.n, &memMarker{})
	if err != nil {
		t.Fatal(err)
	}
	a.Now = func() time.Time { return h.now }
	h.a = a
	t.Cleanup(func() { a.Close() })
	return h
}

func (h *harness) call(method string, p any) Response {
	h.t.Helper()
	b, _ := json.Marshal(p)
	return h.a.Call(method, b)
}

func (h *harness) ok(method string, p any) json.RawMessage {
	h.t.Helper()
	r := h.call(method, p)
	if !r.OK {
		h.t.Fatalf("%s: %s", method, r.Error)
	}
	b, _ := json.Marshal(r.Data)
	return b
}

func (h *harness) fail(method string, p any, code string) {
	h.t.Helper()
	r := h.call(method, p)
	if r.OK || r.Error != code {
		h.t.Fatalf("%s: want %s, got ok=%v err=%s", method, code, r.OK, r.Error)
	}
}

func get[T any](t *testing.T, b json.RawMessage) T {
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (h *harness) setup() {
	h.fail("setup.createOwner", map[string]string{"name": "owner", "password": "secret12"}, "err_licence_first")
	st := get[license.State](h.t, h.ok("setup.startTrial", nil))
	if st.Mode != license.ModeTrial || st.DaysLeft != 14 {
		h.t.Fatalf("trial: %+v", st)
	}
	h.ok("settings.save", map[string]string{"shop_name_ur": "نیا درزی", "shop_name_en": "New Tailor", "phone": "0300-1234567"})
	r := get[map[string]any](h.t, h.ok("setup.createOwner", map[string]string{"name": "owner", "password": "secret12"}))
	if r["recovery_key"] == "" {
		h.t.Fatal("no recovery key")
	}
}

func TestFullFlow(t *testing.T) {
	h := newHarness(t)
	h.setup()
	// after setup, logged-out calls are refused
	h.ok("auth.logout", nil)
	h.fail("customers.list", nil, "err_session")
	h.fail("settings.save", map[string]string{"phone": "1"}, "err_session")
	h.ok("auth.login", map[string]string{"name": "owner", "password": "secret12"})

	cat := get[store.Catalog](t, h.ok("catalog.get", nil))
	if len(cat.Garments) < 5 || len(cat.Stages) < 2 {
		t.Fatalf("catalog: %d garments %d stages", len(cat.Garments), len(cat.Stages))
	}
	g := cat.Garments[0]
	cid := get[int64](t, h.ok("customers.save", map[string]any{"name": "Ali Khan", "phone": "0321-7654321"}))
	vals := map[string]string{}
	for _, f := range g.Fields {
		vals[jsonID(f.ID)] = "20"
	}
	opt := []int64{}
	if len(g.Options) > 0 {
		opt = append(opt, g.Options[0].ID)
	}
	res := get[map[string]int64](t, h.ok("orders.create", map[string]any{
		"customer_id": cid, "advance": 500, "advance_method": "cash", "save_measurements": true,
		"items": []map[string]any{{"garment_type_id": g.ID, "qty": 2, "rate": 1500, "values": vals, "option_ids": opt}},
	}))
	if res["order_no"] != 1001 {
		t.Fatalf("order no %d", res["order_no"])
	}
	o := get[store.Order](t, h.ok("orders.get", map[string]any{"id": res["id"]}))
	if o.Paid != 500 || o.Balance != o.Total-500 || o.Total < 3000 {
		t.Fatalf("order money: %+v", o)
	}
	ms := get[map[string]json.RawMessage](t, h.ok("customers.get", map[string]any{"id": cid}))
	if string(ms["measurements"]) == "[]" || string(ms["measurements"]) == "null" {
		t.Fatal("measurements not saved")
	}
	// worker
	wid := get[int64](t, h.ok("workers.save", map[string]any{"name": "Rashid", "is_active": true, "rates": map[string]float64{jsonID(g.ID): 400}}))
	aid := get[int64](t, h.ok("workers.assign", map[string]any{"item_id": o.Items[0].ID, "worker_id": wid, "task": "stitch"}))
	h.ok("workers.setDone", map[string]any{"id": aid, "done": true})
	h.ok("workers.pay", map[string]any{"worker_id": wid, "amount": 300})
	ws := get[[]store.Worker](t, h.ok("workers.list", nil))
	if ws[0].Earned != 800 || ws[0].Balance != 500 {
		t.Fatalf("worker money: %+v", ws[0])
	}
	// delivery needs the final stage
	h.fail("orders.deliver", map[string]any{"id": o.ID}, "err_not_ready")
	var final int64
	for _, s := range cat.Stages {
		if s.IsFinal {
			final = s.ID
		}
	}
	h.ok("orders.setStage", map[string]any{"item_id": o.Items[0].ID, "stage_id": final})
	h.ok("payments.add", map[string]any{"order_id": o.ID, "amount": o.Balance, "method": "cash"})
	h.ok("orders.deliver", map[string]any{"id": o.ID})
	o = get[store.Order](t, h.ok("orders.get", map[string]any{"id": o.ID}))
	if o.Status != "delivered" || o.Balance != 0 {
		t.Fatalf("after delivery: %s %v", o.Status, o.Balance)
	}
	h.ok("expenses.save", map[string]any{"category_id": cat.ExpenseCats[0].ID, "amount": 200})
	rep := get[store.Report](t, h.ok("reports.get", map[string]string{"from": "2027-01-01", "to": "2027-01-31"}))
	if rep.Income != o.Total || rep.Expenses != 200 || rep.WorkerPaid != 300 || rep.Profit != o.Total-500 {
		t.Fatalf("report: income %v exp %v wp %v profit %v", rep.Income, rep.Expenses, rep.WorkerPaid, rep.Profit)
	}
	h.ok("dashboard.get", nil)
	h.ok("board.get", nil)
	u := h.ok("whatsapp.ready", map[string]any{"id": o.ID})
	if !strings.Contains(string(u), "wa.me/923217654321") {
		t.Fatalf("whatsapp: %s", u)
	}
	// counter user cannot see reports
	h.ok("users.save", map[string]any{"name": "counter", "role": "counter", "is_active": true, "password": "pass1234"})
	h.ok("auth.logout", nil)
	h.ok("auth.login", map[string]string{"name": "counter", "password": "pass1234"})
	h.fail("reports.get", nil, "err_permission")
	ws = get[[]store.Worker](t, h.ok("workers.list", nil))
	if ws[0].Balance != 0 {
		t.Fatal("counter sees worker money")
	}
	h.ok("auth.logout", nil)

	// backup, change data, restore
	h.ok("auth.login", map[string]string{"name": "owner", "password": "secret12"})
	name := get[string](t, h.ok("backup.now", nil))
	h.ok("customers.save", map[string]any{"name": "Later Customer", "phone": "0300"})
	h.now = h.now.Add(time.Minute)
	h.ok("backup.restore", map[string]string{"name": name})
	h.fail("customers.list", nil, "err_session") // logged out after restore
	h.ok("auth.login", map[string]string{"name": "owner", "password": "secret12"})
	cs := get[[]store.Customer](t, h.ok("customers.list", nil))
	if len(cs) != 1 {
		t.Fatalf("restore: %d customers", len(cs))
	}
	h.fail("backup.restore", map[string]string{"name": "../x.ctbak"}, "err_restore_file")
	// a non-backup file is refused
	bad := filepath.Join(h.n.dir, "bad.ctbak")
	os.WriteFile(bad, []byte("hello"), 0o600)
	h.n.open = bad
	h.fail("backup.restore", map[string]string{}, "err_restore_file")
}

func jsonID(id int64) string { b, _ := json.Marshal(id); return string(b) }

func TestLicenceLifecycle(t *testing.T) {
	h := newHarness(t)
	h.setup()
	// trial: day 14 still works, day 15 read-only
	h.now = h.now.AddDate(0, 0, 13)
	h.fail("customers.save", map[string]any{"name": "A", "phone": "1"}, "err_session") // idle logout
	h.ok("auth.login", map[string]string{"name": "owner", "password": "secret12"})
	h.ok("customers.save", map[string]any{"name": "A", "phone": "1"})
	h.now = h.now.AddDate(0, 0, 1)
	h.ok("auth.login", map[string]string{"name": "owner", "password": "secret12"})
	st := get[license.State](t, h.ok("license.state", nil))
	if st.Mode != license.ModeReadOnly || st.GraceDaysLeft != 14 {
		t.Fatalf("grace: %+v", st)
	}
	h.ok("customers.list", nil)
	h.fail("customers.save", map[string]any{"name": "B"}, "err_readonly")
	// after 14 grace days: fully locked except licence entry
	h.now = h.now.AddDate(0, 0, 14)
	h.fail("customers.list", nil, "err_locked")
	h.fail("auth.login", map[string]string{"name": "owner", "password": "secret12"}, "err_locked")
	h.ok("app.info", nil)
	// a key for another computer is refused
	other, _ := license.Sign(h.key, license.Licence{Type: license.TypeYearly, MachineCode: "ZZZZ-ZZZZ-ZZZZ-ZZZZ", Issued: "2027-02-01", Expires: "2028-01-31", ShopName: "X"})
	h.fail("license.activate", map[string]string{"key": other}, "err_licence_machine")
	key, err := license.Sign(h.key, license.Licence{Type: license.TypeYearly, MachineCode: "ABCD-EFGH-JKLM-NPQR", Issued: "2027-02-01", Expires: "2028-01-31", ShopName: "New Tailor"})
	if err != nil {
		t.Fatal(err)
	}
	st = get[license.State](t, h.ok("license.activate", map[string]string{"key": key}))
	if st.Mode != license.ModeActive {
		t.Fatalf("after key: %+v", st)
	}
	h.ok("auth.login", map[string]string{"name": "owner", "password": "secret12"})
	h.ok("customers.save", map[string]any{"name": "B", "phone": "2"})
	cs := get[[]store.Customer](t, h.ok("customers.list", nil))
	if len(cs) != 2 {
		t.Fatalf("data kept: %d", len(cs))
	}
	// clock turned back
	h.ok("app.info", nil)
	h.now = h.now.AddDate(0, 0, -10)
	h.ok("auth.login", map[string]string{"name": "owner", "password": "secret12"})
	h.fail("customers.save", map[string]any{"name": "C"}, "err_clock")
}

func TestTrialMarkerSurvivesNewDatabase(t *testing.T) {
	h := newHarness(t)
	h.setup()
	m := h.a.Marker
	h.a.Close()
	dir := t.TempDir()
	a2, err := Open(filepath.Join(dir, "shop.db"), h.pub, "ABCD-EFGH-JKLM-NPQR", h.n, m)
	if err != nil {
		t.Fatal(err)
	}
	defer a2.Close()
	a2.Now = func() time.Time { return h.now.AddDate(0, 0, 30) }
	r := a2.Call("setup.startTrial", nil)
	b, _ := json.Marshal(r.Data)
	st := get[license.State](t, b)
	if st.Mode == license.ModeTrial {
		t.Fatal("trial restarted with a new database")
	}
}

func TestLoginThrottle(t *testing.T) {
	h := newHarness(t)
	h.setup()
	for i := 0; i < 5; i++ {
		h.fail("auth.login", map[string]string{"name": "owner", "password": "wrong"}, "err_login")
	}
	h.fail("auth.login", map[string]string{"name": "owner", "password": "secret12"}, "err_wait")
	h.now = h.now.Add(31 * time.Second)
	h.ok("auth.login", map[string]string{"name": "owner", "password": "secret12"})
}

func TestWaPhone(t *testing.T) {
	cases := map[string]string{"0300-1234567": "923001234567", "+44 7700 900123": "447700900123", "3001234567": "923001234567", "12": ""}
	for in, want := range cases {
		if got := waPhone(in, "92"); got != want {
			t.Errorf("%s: %s want %s", in, got, want)
		}
	}
}
