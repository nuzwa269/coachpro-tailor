// Package license is the offline licence system: a machine code made from
// the computer, licence keys signed with the seller's Ed25519 private key,
// and the rules for trial, expiry, the read-only period and the lock.
package license

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// Licence types.
const (
	TypeYearly   = "yearly"
	TypeLifetime = "lifetime"
	TypeCustom   = "custom"
)

var typeCodes = map[string]byte{TypeYearly: 1, TypeLifetime: 2, TypeCustom: 3}
var typeNames = map[byte]string{1: TypeYearly, 2: TypeLifetime, 3: TypeCustom}

const (
	keyVersion  = 1
	keyPrefix   = "CPT"
	sigDomain   = "CoachproTailor-licence-v1|"
	maxShopName = 40 // bytes
	lifetimeDay = 0xFFFF
)

var epoch = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// Errors returned by Parse / Verify.
var (
	ErrFormat    = errors.New("licence_format")
	ErrSignature = errors.New("licence_signature")
	ErrMachine   = errors.New("licence_machine")
	ErrNoPubKey  = errors.New("licence_not_prepared")
)

// Licence is what a key contains.
type Licence struct {
	Type        string `json:"type"`
	MachineCode string `json:"machine_code"`
	Issued      string `json:"issued_on"`  // YYYY-MM-DD
	Expires     string `json:"expires_on"` // YYYY-MM-DD, "" for lifetime
	ShopName    string `json:"shop_name"`
}

// ---------- machine code ----------

// MachineCodeFrom turns the computer's identifiers into a short code like
// 7KQ2-M9XA-4TRD-PW3H that the shop sends to the seller.
func MachineCodeFrom(parts ...string) string {
	h := sha256.Sum256([]byte("CoachproTailor|machine|" + strings.Join(parts, "|")))
	return group(b32.EncodeToString(h[:10]), 4)
}

func group(s string, n int) string {
	var out []string
	for i := 0; i < len(s); i += n {
		end := i + n
		if end > len(s) {
			end = len(s)
		}
		out = append(out, s[i:end])
	}
	return strings.Join(out, "-")
}

func compact(s string) string {
	s = strings.ToUpper(s)
	return strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= '2' && r <= '7') {
			return r
		}
		return -1
	}, s)
}

// NormalizeMachineCode accepts a code typed with spaces or small letters.
func NormalizeMachineCode(s string) (string, error) {
	c := compact(s)
	if len(c) != 16 {
		return "", ErrFormat
	}
	if _, err := b32.DecodeString(c); err != nil {
		return "", ErrFormat
	}
	return group(c, 4), nil
}

// ---------- dates ----------

func dayNum(d string) (uint16, error) {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return 0, ErrFormat
	}
	n := int(t.Sub(epoch).Hours() / 24)
	if n < 0 || n >= lifetimeDay {
		return 0, ErrFormat
	}
	return uint16(n), nil
}

func dayStr(n uint16) string { return epoch.AddDate(0, 0, int(n)).Format("2006-01-02") }

// ---------- key encode / decode ----------

func payload(l Licence) ([]byte, error) {
	tc, ok := typeCodes[l.Type]
	if !ok {
		return nil, ErrFormat
	}
	mc, err := NormalizeMachineCode(l.MachineCode)
	if err != nil {
		return nil, err
	}
	mb, _ := b32.DecodeString(compact(mc))
	iss, err := dayNum(l.Issued)
	if err != nil {
		return nil, err
	}
	exp := uint16(lifetimeDay)
	if l.Type != TypeLifetime {
		if exp, err = dayNum(l.Expires); err != nil {
			return nil, err
		}
		if exp < iss {
			return nil, ErrFormat
		}
	}
	name := strings.TrimSpace(l.ShopName)
	for len(name) > maxShopName {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	p := []byte{keyVersion, tc}
	p = append(p, mb...)
	p = binary.BigEndian.AppendUint16(p, iss)
	p = binary.BigEndian.AppendUint16(p, exp)
	p = append(p, byte(len(name)))
	p = append(p, name...)
	return p, nil
}

// Sign makes a licence key. Only the seller's key generator calls this.
func Sign(priv ed25519.PrivateKey, l Licence) (string, error) {
	p, err := payload(l)
	if err != nil {
		return "", err
	}
	sig := ed25519.Sign(priv, append([]byte(sigDomain), p...))
	return keyPrefix + "-" + group(b32.EncodeToString(append(p, sig...)), 5), nil
}

// Parse checks a key's signature with pub and returns what it says.
// It does not check the machine or the dates.
func Parse(pub ed25519.PublicKey, key string) (*Licence, error) {
	if len(pub) != ed25519.PublicKeySize || isZero(pub) {
		return nil, ErrNoPubKey
	}
	k := strings.ToUpper(strings.TrimSpace(key))
	k = strings.TrimPrefix(k, keyPrefix+"-")
	k = strings.TrimPrefix(k, keyPrefix)
	ck := compact(k)
	raw, err := b32.DecodeString(ck)
	if err != nil || len(raw) < 17+ed25519.SignatureSize || b32.EncodeToString(raw) != ck {
		return nil, ErrFormat
	}
	p, sig := raw[:len(raw)-ed25519.SignatureSize], raw[len(raw)-ed25519.SignatureSize:]
	if !ed25519.Verify(pub, append([]byte(sigDomain), p...), sig) {
		return nil, ErrSignature
	}
	if p[0] != keyVersion {
		return nil, ErrFormat
	}
	typ, ok := typeNames[p[1]]
	if !ok {
		return nil, ErrFormat
	}
	n := int(p[16])
	if len(p) != 17+n {
		return nil, ErrFormat
	}
	l := &Licence{
		Type:        typ,
		MachineCode: group(b32.EncodeToString(p[2:12]), 4),
		Issued:      dayStr(binary.BigEndian.Uint16(p[12:14])),
		ShopName:    string(p[17:]),
	}
	if exp := binary.BigEndian.Uint16(p[14:16]); exp != lifetimeDay {
		l.Expires = dayStr(exp)
	}
	return l, nil
}

// Verify parses a key and checks it belongs to this computer.
func Verify(pub ed25519.PublicKey, key, machineCode string) (*Licence, error) {
	l, err := Parse(pub, key)
	if err != nil {
		return nil, err
	}
	mc, err := NormalizeMachineCode(machineCode)
	if err != nil || mc != l.MachineCode {
		return nil, ErrMachine
	}
	return l, nil
}

func isZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}
