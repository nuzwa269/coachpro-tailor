package license

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"
)

func day(s string) time.Time {
	t, _ := time.ParseInLocation("2006-01-02", s, time.Local)
	return t.Add(10 * time.Hour)
}

func TestSignVerify(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	mc := MachineCodeFrom("guid-1", "serial-1")
	for _, l := range []Licence{
		{Type: TypeYearly, MachineCode: mc, Issued: "2027-01-01", Expires: "2027-12-31", ShopName: "Al Noor Tailors"},
		{Type: TypeLifetime, MachineCode: mc, Issued: "2027-01-01", ShopName: "نور ٹیلرز"},
	} {
		key, err := Sign(priv, l)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Verify(pub, key, mc)
		if err != nil {
			t.Fatalf("%s: %v", l.Type, err)
		}
		if got.ShopName != l.ShopName || got.Expires != l.Expires || got.Type != l.Type {
			t.Fatalf("round trip: %+v vs %+v", got, l)
		}
		if _, err := Verify(pub, key, MachineCodeFrom("guid-2", "serial-1")); err == nil {
			t.Fatal("key worked on another machine")
		}
		bad := []byte(key)
		i := len(bad) - 8
		for bad[i] == '-' {
			i--
		}
		if bad[i] == 'A' {
			bad[i] = 'B'
		} else {
			bad[i] = 'A'
		}
		if _, err := Verify(pub, string(bad), mc); err == nil {
			t.Fatal("changed key accepted")
		}
		other, _, _ := ed25519.GenerateKey(rand.Reader)
		if _, err := Verify(other, key, mc); err == nil {
			t.Fatal("key from another seller accepted")
		}
		if _, err := Verify(make([]byte, 32), key, mc); err == nil || err.Error() != "licence_not_prepared" {
			t.Fatalf("unprepared: %v", err)
		}
	}
}

func TestEvaluate(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	mc := MachineCodeFrom("a", "b")
	p := DefaultPolicy
	st := Stored{TrialStartedOn: "2027-01-01"}
	check := func(now, mode string, canWrite bool) State {
		t.Helper()
		s := Evaluate(p, pub, mc, st, day(now))
		if s.Mode != mode || s.CanWrite != canWrite {
			t.Fatalf("%s: got %s write=%v, want %s", now, s.Mode, s.CanWrite, mode)
		}
		return s
	}
	if s := Evaluate(p, pub, mc, Stored{}, day("2027-01-01")); s.Mode != ModeNone {
		t.Fatalf("fresh: %s", s.Mode)
	}
	check("2027-01-01", ModeTrial, true)
	check("2027-01-14", ModeTrial, true)
	s := check("2027-01-15", ModeReadOnly, false)
	if s.GraceDaysLeft != 14 {
		t.Fatalf("grace days %d", s.GraceDaysLeft)
	}
	check("2027-01-28", ModeReadOnly, false)
	check("2027-01-29", ModeLocked, false)
	// yearly key
	key, _ := Sign(priv, Licence{Type: TypeYearly, MachineCode: mc, Issued: "2027-02-01", Expires: "2028-01-31", ShopName: "X"})
	st.Key = key
	check("2027-02-01", ModeActive, true)
	check("2028-01-31", ModeActive, true)
	check("2028-02-01", ModeReadOnly, false)
	check("2028-02-15", ModeLocked, false)
	// clock turned back
	st.LastSeenOn = "2027-06-10"
	check("2027-06-01", ModeClock, false)
	check("2027-06-09", ModeActive, true)
	// lifetime
	key, _ = Sign(priv, Licence{Type: TypeLifetime, MachineCode: mc, Issued: "2027-02-01", ShopName: "X"})
	st = Stored{Key: key, TrialStartedOn: "2027-01-01"}
	check("2040-01-01", ModeActive, true)
}

func TestSlotMarkers(t *testing.T) {
	if string(SlotStart) != "CPT#PUBKEY#SLOT<" || string(SlotEnd) != ">TOLS#YEKBUP#TPC" {
		t.Fatal("markers")
	}
}
