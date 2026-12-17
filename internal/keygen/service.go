package keygen

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"coachpro/internal/license"
)

// Native is what the seller's window provides (file dialogs).
type Native interface {
	SaveFile(title, defaultName, filterName, ext string, write func(path string) error) (bool, error)
	OpenFile(title, filterName, ext string) (string, error)
}

// Service answers the seller tool's screens.
type Service struct {
	mu     sync.Mutex
	Dir    string // %APPDATA%\CoachproKeygen
	Native Native
	Now    func() time.Time
	priv   ed25519.PrivateKey
	tries  int
	waitTo time.Time
}

// NewService uses dir for the key file and the sales register.
func NewService(dir string, n Native) *Service {
	return &Service{Dir: dir, Native: n, Now: time.Now}
}

func (s *Service) keyPath() string    { return filepath.Join(s.Dir, "seller-key.cpkey") }
func (s *Service) register() Register { return Register{Path: filepath.Join(s.Dir, "sales.json")} }

// Fingerprint is a short, readable id of a public key, to compare copies.
func Fingerprint(pub ed25519.PublicKey) string {
	h := sha256.Sum256(pub)
	x := strings.ToUpper(hex.EncodeToString(h[:6]))
	return x[:4] + "-" + x[4:8] + "-" + x[8:]
}

type resp struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

// CallJSON runs one call and returns JSON.
func (s *Service) CallJSON(method, params string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.call(method, json.RawMessage(params))
	r := resp{OK: err == nil, Data: data}
	if err != nil {
		r.Error = err.Error()
	}
	b, _ := json.Marshal(r)
	return string(b)
}

func (s *Service) call(method string, p json.RawMessage) (any, error) {
	if len(p) == 0 || string(p) == "null" {
		p = json.RawMessage("{}")
	}
	var in struct {
		Password string `json:"password"`
		Confirm  string `json:"confirm"`
		Key      string `json:"key"`
		Sale     Sale   `json:"sale"`
	}
	if err := json.Unmarshal(p, &in); err != nil {
		return nil, errors.New("bad request")
	}
	switch method {
	case "state":
		return s.state()
	case "create":
		if _, err := os.Stat(s.keyPath()); err == nil {
			return nil, errors.New("a seller key already exists on this computer")
		}
		if in.Password != in.Confirm {
			return nil, errors.New("the two passwords do not match")
		}
		data, _, err := NewKeyFile(in.Password)
		if err != nil {
			return nil, err
		}
		if err := WriteFileAtomic(s.keyPath(), data); err != nil {
			return nil, err
		}
		priv, err := Unlock(data, in.Password)
		if err != nil {
			return nil, err
		}
		s.priv = priv
		return s.state()
	case "unlock":
		if s.Now().Before(s.waitTo) {
			return nil, errors.New("too many wrong tries; wait 30 seconds")
		}
		data, err := os.ReadFile(s.keyPath())
		if err != nil {
			return nil, errors.New("no seller key on this computer yet")
		}
		priv, err := Unlock(data, in.Password)
		if err != nil {
			if errors.Is(err, ErrPassword) {
				s.tries++
				if s.tries >= 5 {
					s.tries, s.waitTo = 0, s.Now().Add(30*time.Second)
				}
			}
			return nil, err
		}
		s.tries, s.priv = 0, priv
		return s.state()
	case "lock":
		s.priv = nil
		return s.state()
	case "importKey":
		if _, err := os.Stat(s.keyPath()); err == nil {
			return nil, errors.New("a seller key already exists on this computer")
		}
		path, err := s.Native.OpenFile("Open seller key file", "Coachpro seller key", "cpkey")
		if err != nil || path == "" {
			return false, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if _, err := ReadPublic(data); err != nil {
			return nil, err
		}
		return true, WriteFileAtomic(s.keyPath(), data)
	case "backupKey":
		data, err := os.ReadFile(s.keyPath())
		if err != nil {
			return nil, errors.New("no seller key on this computer yet")
		}
		return s.Native.SaveFile("Save a copy of the seller key", "coachpro-seller-key.cpkey", "Coachpro seller key", "cpkey",
			func(path string) error { return os.WriteFile(path, data, 0o600) })
	case "issue":
		if s.priv == nil {
			return nil, errors.New("unlock the seller key first")
		}
		sale := in.Sale
		if err := Issue(s.priv, &sale, s.Now()); err != nil {
			return nil, err
		}
		if err := s.register().Add(sale); err != nil {
			return nil, err
		}
		return map[string]any{"sale": sale, "message": Message(sale)}, nil
	case "sales":
		list, err := s.register().Load()
		if err != nil {
			return nil, err
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].At > list[j].At })
		return list, nil
	case "message":
		return Message(in.Sale), nil
	case "exportCSV":
		b, err := s.register().CSV()
		if err != nil {
			return nil, err
		}
		return s.Native.SaveFile("Save sales list", "coachpro-sales-"+s.Now().Format("2006-01-02")+".csv", "CSV (Excel)", "csv",
			func(path string) error { return os.WriteFile(path, b, 0o600) })
	case "prepareApp":
		return s.prepareApp()
	case "checkKey":
		pub, err := s.public()
		if err != nil {
			return nil, err
		}
		l, err := license.Parse(pub, in.Key)
		if err != nil {
			return nil, errors.New("this key was not made with your seller key, or it is typed wrong")
		}
		return l, nil
	}
	return nil, errors.New("unknown action")
}

func (s *Service) public() (ed25519.PublicKey, error) {
	data, err := os.ReadFile(s.keyPath())
	if err != nil {
		return nil, errors.New("no seller key on this computer yet")
	}
	return ReadPublic(data)
}

func (s *Service) state() (any, error) {
	st := map[string]any{"has_key": false, "unlocked": s.priv != nil, "dir": s.Dir, "today": s.Now().Format("2006-01-02")}
	if pub, err := s.public(); err == nil {
		st["has_key"] = true
		st["fingerprint"] = Fingerprint(pub)
	}
	if list, err := s.register().Load(); err == nil {
		st["sales"] = len(list)
	}
	return st, nil
}

// prepareApp writes the seller's public key into a copy of the shop app.
func (s *Service) prepareApp() (any, error) {
	pub, err := s.public()
	if err != nil {
		return nil, err
	}
	path, err := s.Native.OpenFile("Choose CoachproTailor.exe", "Coachpro Tailor app", "exe")
	if err != nil || path == "" {
		return false, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() > 200<<20 {
		return nil, ErrExeMarker
	}
	exe, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out, err := PatchExe(exe, pub)
	if err != nil {
		return nil, err
	}
	saved, err := s.Native.SaveFile("Save the prepared app", "CoachproTailor.exe", "Program", "exe",
		func(dst string) error {
			if filepath.Clean(dst) == filepath.Clean(path) {
				return WriteFileAtomic(dst, out)
			}
			return os.WriteFile(dst, out, 0o755)
		})
	if err != nil || !saved {
		return false, err
	}
	return map[string]any{"fingerprint": Fingerprint(pub)}, nil
}
