// Package keygen is the seller's side of the licence system: it keeps the
// Ed25519 private key in a password-protected file, issues licence keys,
// keeps a sales register, and writes the matching public key into a copy
// of the Coachpro Tailor exe.
package keygen

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"coachpro/internal/license"
)

const kdfIter = 600000

// Errors shown to the seller.
var (
	ErrPassword    = errors.New("wrong password")
	ErrWeak        = errors.New("password must be at least 8 characters")
	ErrKeyFile     = errors.New("not a Coachpro seller key file")
	ErrExeMarker   = errors.New("this file is not a Coachpro Tailor app, or it is damaged")
	ErrExePrepared = errors.New("this app copy is already prepared with a different seller key")
)

// KeyFile is the seller key, encrypted with the seller's password.
type KeyFile struct {
	App    string `json:"app"`
	V      int    `json:"v"`
	Iter   int    `json:"iter"`
	Salt   string `json:"salt"`
	Nonce  string `json:"nonce"`
	Sealed string `json:"sealed"`
	Public string `json:"public"`
	Made   string `json:"made"`
}

func deriveKey(pw string, salt []byte, iter int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, pw, salt, iter, 32)
}

// NewKeyFile makes a new seller key pair protected by pw.
func NewKeyFile(pw string) ([]byte, ed25519.PublicKey, error) {
	if utf8.RuneCountInString(pw) < 8 {
		return nil, nil, ErrWeak
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	salt := make([]byte, 16)
	nonce := make([]byte, 12)
	if _, err := rand.Read(salt); err != nil {
		return nil, nil, err
	}
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	k, err := deriveKey(pw, salt, kdfIter)
	if err != nil {
		return nil, nil, err
	}
	block, _ := aes.NewCipher(k)
	gcm, _ := cipher.NewGCM(block)
	sealed := gcm.Seal(nil, nonce, priv.Seed(), []byte("CoachproSellerKey"))
	f := KeyFile{App: "CoachproTailorSeller", V: 1, Iter: kdfIter, Salt: hex.EncodeToString(salt), Nonce: hex.EncodeToString(nonce),
		Sealed: hex.EncodeToString(sealed), Public: hex.EncodeToString(pub), Made: time.Now().Format("2006-01-02")}
	b, err := json.MarshalIndent(f, "", " ")
	return b, pub, err
}

// ReadPublic returns the public key stored in a key file (no password).
func ReadPublic(data []byte) (ed25519.PublicKey, error) {
	var f KeyFile
	if err := json.Unmarshal(data, &f); err != nil || f.App != "CoachproTailorSeller" || f.V != 1 {
		return nil, ErrKeyFile
	}
	pub, err := hex.DecodeString(f.Public)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, ErrKeyFile
	}
	return pub, nil
}

// Unlock opens a key file with the password.
func Unlock(data []byte, pw string) (ed25519.PrivateKey, error) {
	var f KeyFile
	if err := json.Unmarshal(data, &f); err != nil || f.App != "CoachproTailorSeller" || f.V != 1 || f.Iter < 100000 {
		return nil, ErrKeyFile
	}
	salt, e1 := hex.DecodeString(f.Salt)
	nonce, e2 := hex.DecodeString(f.Nonce)
	sealed, e3 := hex.DecodeString(f.Sealed)
	pub, e4 := hex.DecodeString(f.Public)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || len(nonce) != 12 {
		return nil, ErrKeyFile
	}
	k, err := deriveKey(pw, salt, f.Iter)
	if err != nil {
		return nil, err
	}
	block, _ := aes.NewCipher(k)
	gcm, _ := cipher.NewGCM(block)
	seed, err := gcm.Open(nil, nonce, sealed, []byte("CoachproSellerKey"))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, ErrPassword
	}
	priv := ed25519.NewKeyFromSeed(seed)
	if !bytes.Equal(priv.Public().(ed25519.PublicKey), pub) {
		return nil, ErrKeyFile
	}
	return priv, nil
}

// PatchExe returns a copy of an app exe with pub written into its key slot.
func PatchExe(exe []byte, pub ed25519.PublicKey) ([]byte, error) {
	start := bytes.Index(exe, license.SlotStart)
	if start < 0 || bytes.Index(exe[start+1:], license.SlotStart) >= 0 {
		return nil, ErrExeMarker
	}
	keyAt := start + len(license.SlotStart)
	endAt := keyAt + ed25519.PublicKeySize
	if endAt+len(license.SlotEnd) > len(exe) || !bytes.Equal(exe[endAt:endAt+len(license.SlotEnd)], license.SlotEnd) {
		return nil, ErrExeMarker
	}
	cur := exe[keyAt:endAt]
	if !bytes.Equal(cur, make([]byte, 32)) && !bytes.Equal(cur, pub) {
		return nil, ErrExePrepared
	}
	out := make([]byte, len(exe))
	copy(out, exe)
	copy(out[keyAt:endAt], pub)
	return out, nil
}

// ExeKey reads the public key written in an app exe (zeros if unprepared).
func ExeKey(exe []byte) (ed25519.PublicKey, error) {
	start := bytes.Index(exe, license.SlotStart)
	if start < 0 {
		return nil, ErrExeMarker
	}
	keyAt := start + len(license.SlotStart)
	if keyAt+32 > len(exe) {
		return nil, ErrExeMarker
	}
	return append([]byte(nil), exe[keyAt:keyAt+32]...), nil
}

// Sale is one issued key in the sales register.
type Sale struct {
	At          string  `json:"at"`
	ShopName    string  `json:"shop_name"`
	Phone       string  `json:"phone"`
	MachineCode string  `json:"machine_code"`
	Type        string  `json:"type"`
	Expires     string  `json:"expires_on"`
	Amount      float64 `json:"amount"`
	Note        string  `json:"note"`
	Key         string  `json:"key"`
}

// Issue signs a key for a sale.
func Issue(priv ed25519.PrivateKey, s *Sale, today time.Time) error {
	mc, err := license.NormalizeMachineCode(s.MachineCode)
	if err != nil {
		return errors.New("machine code is not valid (it has 16 letters and numbers)")
	}
	s.MachineCode = mc
	s.ShopName = strings.TrimSpace(s.ShopName)
	if s.ShopName == "" {
		return errors.New("shop name is needed")
	}
	switch s.Type {
	case license.TypeLifetime:
		s.Expires = ""
	case license.TypeYearly:
		if s.Expires == "" {
			s.Expires = today.AddDate(1, 0, -1).Format("2006-01-02")
		}
	case license.TypeCustom:
	default:
		return errors.New("choose a licence type")
	}
	if s.Type != license.TypeLifetime {
		e, err := time.Parse("2006-01-02", s.Expires)
		if err != nil || e.Before(today.Truncate(24*time.Hour)) {
			return errors.New("end date must be today or later")
		}
	}
	if s.Amount < 0 || s.Amount > 1e9 {
		return errors.New("amount is not valid")
	}
	key, err := license.Sign(priv, license.Licence{Type: s.Type, MachineCode: mc, Issued: today.Format("2006-01-02"), Expires: s.Expires, ShopName: s.ShopName})
	if err != nil {
		return err
	}
	s.Key = key
	s.At = today.Format("2006-01-02 15:04")
	return nil
}

// Register is the list of all keys issued, kept as JSON.
type Register struct{ Path string }

// Load reads the register.
func (r Register) Load() ([]Sale, error) {
	b, err := os.ReadFile(r.Path)
	if errors.Is(err, os.ErrNotExist) {
		return []Sale{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Sale
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Add appends a sale and saves the register safely.
func (r Register) Add(s Sale) error {
	list, err := r.Load()
	if err != nil {
		return err
	}
	list = append(list, s)
	b, err := json.MarshalIndent(list, "", " ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(r.Path, b)
}

// CSV returns the register as a spreadsheet file (UTF-8 with BOM for Excel).
func (r Register) CSV() ([]byte, error) {
	list, err := r.Load()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"Date", "Shop", "Phone", "Machine code", "Type", "Ends on", "Amount", "Note", "Key"})
	for _, s := range list {
		_ = w.Write([]string{s.At, s.ShopName, s.Phone, s.MachineCode, s.Type, s.Expires, strconv.FormatFloat(s.Amount, 'f', -1, 64), s.Note, s.Key})
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// WriteFileAtomic writes via a temp file and rename.
func WriteFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Message is a ready text for WhatsApp with the key.
func Message(s Sale) string {
	end := "ہمیشہ کے لیے"
	if s.Expires != "" {
		end = s.Expires + " تک"
	}
	return "السلام علیکم،\nCoachpro Tailor کی لائسنس کی (" + s.ShopName + ")، " + end + ":\n\n" + s.Key +
		"\n\nایپ میں لائسنس کی اسکرین کھولیں اور یہ کی ڈالیں۔ شکریہ!"
}
