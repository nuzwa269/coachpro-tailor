package store

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const pbkdf2Iter = 210000

// HashPassword returns a self-describing PBKDF2-SHA256 hash.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pw, salt, pbkdf2Iter, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2$%d$%s$%s", pbkdf2Iter, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// CheckPassword compares pw against a stored hash in constant time.
func CheckPassword(stored, pw string) bool {
	p := strings.Split(stored, "$")
	if len(p) != 4 || p[0] != "pbkdf2" {
		return false
	}
	iter, err := strconv.Atoi(p[1])
	if err != nil || iter < 1000 || iter > 5000000 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(p[2])
	want, err2 := base64.RawStdEncoding.DecodeString(p[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

func validPassword(pw string) error {
	if utf8.RuneCountInString(pw) < 6 || len(pw) > 200 {
		return uerr("err_password_short")
	}
	return nil
}

// User is a person who can log in.
type User struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	IsActive bool   `json:"is_active"`
}

// HasUsers reports whether the first owner was created yet.
func (s *Store) HasUsers(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n > 0, err
}

// NewRecoveryKey makes a printable key like ABCD-EFGH-IJKL-MNOP-QRST.
func NewRecoveryKey() (string, error) {
	b := make([]byte, 15)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	s := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b) // 24 chars
	var parts []string
	for i := 0; i < len(s); i += 4 {
		parts = append(parts, s[i:i+4])
	}
	return strings.Join(parts, "-"), nil
}

func normKey(k string) string {
	k = strings.ToUpper(k)
	return strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, k)
}

// CreateFirstOwner creates the owner account during setup and returns the
// recovery key the shop must print and keep.
func (s *Store) CreateFirstOwner(ctx context.Context, name, pw string) (*User, string, error) {
	name = cleanLine(name, 40)
	if name == "" {
		return nil, "", uerr("err_name_required")
	}
	if err := validPassword(pw); err != nil {
		return nil, "", err
	}
	has, err := s.HasUsers(ctx)
	if err != nil {
		return nil, "", err
	}
	if has {
		return nil, "", uerr("err_already_setup")
	}
	hash, err := HashPassword(pw)
	if err != nil {
		return nil, "", err
	}
	rk, err := NewRecoveryKey()
	if err != nil {
		return nil, "", err
	}
	rkHash, err := HashPassword(normKey(rk))
	if err != nil {
		return nil, "", err
	}
	now := s.stamp()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO users(name,password_hash,role,is_active,created_at,updated_at) VALUES(?,?,'owner',1,?,?)`, name, hash, now, now)
	if err != nil {
		return nil, "", err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES('recovery_hash',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, rkHash); err != nil {
		return nil, "", err
	}
	if err := tx.Commit(); err != nil {
		return nil, "", err
	}
	return &User{ID: id, Name: name, Role: "owner", IsActive: true}, rk, nil
}

// Login checks a name and password.
func (s *Store) Login(ctx context.Context, name, pw string) (*User, error) {
	var u User
	var hash string
	var active int
	err := s.DB.QueryRowContext(ctx, `SELECT id,name,role,is_active,password_hash FROM users WHERE name=? COLLATE NOCASE`, strings.TrimSpace(name)).
		Scan(&u.ID, &u.Name, &u.Role, &active, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		CheckPassword("pbkdf2$210000$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", pw) // same time as a real check
		return nil, uerr("err_login")
	}
	if err != nil {
		return nil, err
	}
	if !CheckPassword(hash, pw) || active == 0 {
		return nil, uerr("err_login")
	}
	u.IsActive = true
	return &u, nil
}

// GetUser loads one user.
func (s *Store) GetUser(ctx context.Context, id int64) (*User, error) {
	var u User
	var active int
	err := s.DB.QueryRowContext(ctx, `SELECT id,name,role,is_active FROM users WHERE id=?`, id).Scan(&u.ID, &u.Name, &u.Role, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	u.IsActive = active == 1
	return &u, err
}

// Recover resets an owner's password with the printed recovery key.
func (s *Store) Recover(ctx context.Context, name, key, newPw string) error {
	if err := validPassword(newPw); err != nil {
		return err
	}
	stored, err := s.Setting(ctx, "recovery_hash")
	if err != nil {
		return err
	}
	if stored == "" || !CheckPassword(stored, normKey(key)) {
		return uerr("err_recovery_key")
	}
	hash, err := HashPassword(newPw)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE users SET password_hash=?, is_active=1, updated_at=? WHERE name=? COLLATE NOCASE AND role='owner'`, hash, s.stamp(), strings.TrimSpace(name))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return uerr("err_owner_not_found")
	}
	return nil
}

// NewRecoveryKeyFor replaces the recovery key (owner only, from Users screen).
func (s *Store) ResetRecoveryKey(ctx context.Context) (string, error) {
	rk, err := NewRecoveryKey()
	if err != nil {
		return "", err
	}
	h, err := HashPassword(normKey(rk))
	if err != nil {
		return "", err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES('recovery_hash',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, h)
	return rk, err
}

// Users lists all users.
func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,name,role,is_active FROM users ORDER BY role DESC, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		var a int
		if err := rows.Scan(&u.ID, &u.Name, &u.Role, &a); err != nil {
			return nil, err
		}
		u.IsActive = a == 1
		out = append(out, u)
	}
	return out, rows.Err()
}

// UserInput is what the Users screen sends.
type UserInput struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	IsActive bool   `json:"is_active"`
	Password string `json:"password"`
}

// SaveUser adds or edits a user. A new user needs a password; an edit
// changes the password only when one is given.
func (s *Store) SaveUser(ctx context.Context, in UserInput) (int64, error) {
	in.Name = cleanLine(in.Name, 40)
	if in.Name == "" {
		return 0, uerr("err_name_required")
	}
	if in.Role != "owner" && in.Role != "counter" {
		return 0, uerr("err_role")
	}
	now := s.stamp()
	var hash string
	if in.Password != "" || in.ID == 0 {
		if err := validPassword(in.Password); err != nil {
			return 0, err
		}
		h, err := HashPassword(in.Password)
		if err != nil {
			return 0, err
		}
		hash = h
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var dup int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE name=? COLLATE NOCASE AND id<>?`, in.Name, in.ID).Scan(&dup); err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, uerr("err_user_exists")
	}
	id := in.ID
	if id == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO users(name,password_hash,role,is_active,created_at,updated_at) VALUES(?,?,?,?,?,?)`, in.Name, hash, in.Role, b2i(in.IsActive), now, now)
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
	} else {
		res, err := tx.ExecContext(ctx, `UPDATE users SET name=?, role=?, is_active=?, updated_at=? WHERE id=?`, in.Name, in.Role, b2i(in.IsActive), now, id)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return 0, ErrNotFound
		}
		if hash != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=?`, hash, id); err != nil {
				return 0, err
			}
		}
	}
	var owners int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role='owner' AND is_active=1`).Scan(&owners); err != nil {
		return 0, err
	}
	if owners == 0 {
		return 0, uerr("err_last_owner")
	}
	return id, tx.Commit()
}

// ChangeOwnPassword lets a logged-in user change their password.
func (s *Store) ChangeOwnPassword(ctx context.Context, userID int64, oldPw, newPw string) error {
	var hash string
	if err := s.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id=?`, userID).Scan(&hash); err != nil {
		return err
	}
	if !CheckPassword(hash, oldPw) {
		return uerr("err_old_password")
	}
	if err := validPassword(newPw); err != nil {
		return err
	}
	nh, err := HashPassword(newPw)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE users SET password_hash=?, updated_at=? WHERE id=?`, nh, s.stamp(), userID)
	return err
}
