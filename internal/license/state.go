package license

import (
	"crypto/ed25519"
	"time"
)

// Modes the app can be in.
const (
	ModeNone     = "none"     // never activated: setup must start the trial or enter a key
	ModeTrial    = "trial"    // free trial running
	ModeActive   = "active"   // paid licence running
	ModeReadOnly = "readonly" // licence or trial ended: the grace days, old data only
	ModeLocked   = "locked"   // grace days over: only the licence screen opens
	ModeClock    = "clock"    // computer date was moved back: fix the date
)

// Policy holds the rules the shop owner agreed. Change them here only.
type Policy struct {
	TrialDays int // length of the free trial, counting the first day
	GraceDays int // read-only days after the licence or trial ends
	// AfterGrace is what happens when the grace days are over:
	// ModeLocked (only the licence screen) or ModeReadOnly (keep showing data).
	AfterGrace string
	// ClockSlackDays is how far back the date may move before it is refused.
	ClockSlackDays int
}

// DefaultPolicy: 14-day trial; when it ends, 14 days read-only with a
// warning on every start; after that the app is locked until a new key.
var DefaultPolicy = Policy{TrialDays: 14, GraceDays: 14, AfterGrace: ModeLocked, ClockSlackDays: 2}

// Stored is what the app keeps about its licence.
type Stored struct {
	Key            string
	TrialStartedOn string // YYYY-MM-DD
	LastSeenOn     string // YYYY-MM-DD, latest date the app was opened
}

// State is the licence situation shown to the user and used to allow or
// refuse changes.
type State struct {
	Mode          string   `json:"mode"`
	Prepared      bool     `json:"prepared"` // a seller public key is built in
	MachineCode   string   `json:"machine_code"`
	Licence       *Licence `json:"licence,omitempty"`
	KeyProblem    string   `json:"key_problem,omitempty"` // why a stored key was not accepted
	TrialStarted  string   `json:"trial_started_on,omitempty"`
	EndsOn        string   `json:"ends_on,omitempty"` // last working day ("" = never)
	DaysLeft      int      `json:"days_left"`         // days of work left including today
	GraceEndsOn   string   `json:"grace_ends_on,omitempty"`
	GraceDaysLeft int      `json:"grace_days_left"`
	CanWrite      bool     `json:"can_write"`
	Today         string   `json:"today"`
	LastSeenOn    string   `json:"last_seen_on,omitempty"`
}

func parseDay(d string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", d)
	return t, err == nil
}

func days(a, b time.Time) int { return int(b.Sub(a).Hours() / 24) }

// Evaluate works out the licence state for today.
func Evaluate(p Policy, pub ed25519.PublicKey, machine string, st Stored, now time.Time) State {
	today, _ := parseDay(now.Format("2006-01-02"))
	s := State{MachineCode: machine, Today: today.Format("2006-01-02"), TrialStarted: st.TrialStartedOn,
		Prepared: len(pub) == ed25519.PublicKeySize && !isZero(pub), LastSeenOn: st.LastSeenOn}

	if last, ok := parseDay(st.LastSeenOn); ok && days(today, last) > p.ClockSlackDays {
		s.Mode = ModeClock
		return s
	}

	var end time.Time
	hasEnd := false
	if st.Key != "" {
		l, err := Verify(pub, st.Key, machine)
		if err != nil {
			s.KeyProblem = err.Error()
		} else {
			s.Licence = l
			if l.Type == TypeLifetime {
				s.Mode, s.CanWrite = ModeActive, true
				return s
			}
			end, _ = parseDay(l.Expires)
			hasEnd = true
			if !today.After(end) {
				s.Mode, s.CanWrite = ModeActive, true
				s.EndsOn = l.Expires
				s.DaysLeft = days(today, end) + 1
				return s
			}
		}
	}
	if start, ok := parseDay(st.TrialStartedOn); ok {
		tEnd := start.AddDate(0, 0, p.TrialDays-1)
		if !today.After(tEnd) && (s.Licence == nil) {
			s.Mode, s.CanWrite = ModeTrial, true
			s.EndsOn = tEnd.Format("2006-01-02")
			s.DaysLeft = days(today, tEnd) + 1
			return s
		}
		if !hasEnd || tEnd.After(end) {
			end, hasEnd = tEnd, true
		}
	}
	if !hasEnd {
		s.Mode = ModeNone
		return s
	}
	s.EndsOn = end.Format("2006-01-02")
	gEnd := end.AddDate(0, 0, p.GraceDays)
	s.GraceEndsOn = gEnd.Format("2006-01-02")
	if !today.After(gEnd) {
		s.Mode = ModeReadOnly
		s.GraceDaysLeft = days(today, gEnd) + 1
		return s
	}
	s.Mode = p.AfterGrace
	return s
}
