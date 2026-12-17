// Package store holds the shop's data in one local SQLite file and all the
// business rules that work on it (customers, orders, workers, money).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// AppID is written into the SQLite header (PRAGMA application_id) so that
// a backup file can be recognised as a Coachpro Tailor database.
const AppID = 0x43505431 // "CPT1"

// SchemaVersion is the current database layout version.
const SchemaVersion = 1

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not_found")

// UserError is an error whose Code is shown to the user through the
// translation files (for example "err_phone_required").
type UserError struct{ Code string }

func (e *UserError) Error() string { return e.Code }

func uerr(code string) error { return &UserError{Code: code} }

// Store wraps the database handle.
type Store struct {
	DB   *sql.DB
	Path string
	Now  func() time.Time
}

// Open opens (and creates or upgrades) the database at path.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer, keeps SQLite simple and safe
	s := &Store{DB: db, Path: path, Now: time.Now}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) today() string { return s.Now().Format("2006-01-02") }
func (s *Store) stamp() string { return s.Now().Format("2006-01-02 15:04:05") }

// IsCoachproDB reports whether the SQLite file at path carries our app id.
func IsCoachproDB(path string) (bool, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return false, err
	}
	defer db.Close()
	var id int64
	if err := db.QueryRow("PRAGMA application_id").Scan(&id); err != nil {
		return false, err
	}
	var ok string
	if err := db.QueryRow("PRAGMA quick_check").Scan(&ok); err != nil {
		return false, err
	}
	return id == AppID && ok == "ok", nil
}

func (s *Store) migrate() error {
	var ver int
	if err := s.DB.QueryRow("PRAGMA user_version").Scan(&ver); err != nil {
		return err
	}
	if ver > SchemaVersion {
		return fmt.Errorf("database was made by a newer version of the app (schema %d)", ver)
	}
	if ver == SchemaVersion {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if ver < 1 {
		if _, err := tx.Exec(schemaV1); err != nil {
			return fmt.Errorf("create schema: %w", err)
		}
		if err := seedDefaults(tx, s.stamp()); err != nil {
			return fmt.Errorf("seed: %w", err)
		}
	}
	// Future upgrades go here: if ver < 2 { ... }
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion)); err != nil {
		return err
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA application_id = %d", AppID)); err != nil {
		return err
	}
	return tx.Commit()
}

const schemaV1 = `
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '');
CREATE TABLE users (
  id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE COLLATE NOCASE,
  password_hash TEXT NOT NULL, role TEXT NOT NULL CHECK (role IN ('owner','counter')),
  is_active INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE garment_types (
  id INTEGER PRIMARY KEY, name_ur TEXT NOT NULL, name_en TEXT NOT NULL,
  base_rate REAL NOT NULL DEFAULT 0, default_days INTEGER NOT NULL DEFAULT 0,
  sort_order INTEGER NOT NULL DEFAULT 0, is_active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE measurement_fields (
  id INTEGER PRIMARY KEY, garment_type_id INTEGER NOT NULL REFERENCES garment_types(id) ON DELETE CASCADE,
  name_ur TEXT NOT NULL, name_en TEXT NOT NULL, unit TEXT NOT NULL DEFAULT 'in',
  sort_order INTEGER NOT NULL DEFAULT 0, is_active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE design_options (
  id INTEGER PRIMARY KEY, garment_type_id INTEGER NOT NULL REFERENCES garment_types(id) ON DELETE CASCADE,
  group_ur TEXT NOT NULL, group_en TEXT NOT NULL, name_ur TEXT NOT NULL, name_en TEXT NOT NULL,
  extra_price REAL NOT NULL DEFAULT 0, sort_order INTEGER NOT NULL DEFAULT 0, is_active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE order_stages (
  id INTEGER PRIMARY KEY, name_ur TEXT NOT NULL, name_en TEXT NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0, is_final INTEGER NOT NULL DEFAULT 0, is_active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE customers (
  id INTEGER PRIMARY KEY, name TEXT NOT NULL, phone TEXT NOT NULL DEFAULT '', address TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE INDEX idx_customers_phone ON customers(phone);
CREATE TABLE measurements (
  id INTEGER PRIMARY KEY, customer_id INTEGER NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
  garment_type_id INTEGER NOT NULL REFERENCES garment_types(id),
  values_json TEXT NOT NULL DEFAULT '{}', taken_on TEXT NOT NULL, notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE INDEX idx_measurements_cust ON measurements(customer_id, garment_type_id, taken_on);
CREATE TABLE orders (
  id INTEGER PRIMARY KEY, order_no INTEGER NOT NULL UNIQUE, customer_id INTEGER NOT NULL REFERENCES customers(id),
  booked_on TEXT NOT NULL, trial_on TEXT NOT NULL DEFAULT '', due_on TEXT NOT NULL DEFAULT '',
  discount REAL NOT NULL DEFAULT 0, urgent_fee REAL NOT NULL DEFAULT 0, total REAL NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','delivered','cancelled')),
  delivered_on TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', user_id INTEGER,
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE INDEX idx_orders_due ON orders(status, due_on);
CREATE INDEX idx_orders_customer ON orders(customer_id);
CREATE TABLE order_items (
  id INTEGER PRIMARY KEY, order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  garment_type_id INTEGER NOT NULL REFERENCES garment_types(id),
  garment_ur TEXT NOT NULL, garment_en TEXT NOT NULL,
  qty INTEGER NOT NULL DEFAULT 1, rate REAL NOT NULL DEFAULT 0, design_extra REAL NOT NULL DEFAULT 0,
  amount REAL NOT NULL DEFAULT 0, measurement_json TEXT NOT NULL DEFAULT '[]', design_json TEXT NOT NULL DEFAULT '[]',
  fabric_source TEXT NOT NULL DEFAULT 'customer', fabric_note TEXT NOT NULL DEFAULT '',
  stage_id INTEGER REFERENCES order_stages(id), photo_path TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE INDEX idx_items_order ON order_items(order_id);
CREATE INDEX idx_items_stage ON order_items(stage_id);
CREATE TABLE payments (
  id INTEGER PRIMARY KEY, order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  amount REAL NOT NULL, method TEXT NOT NULL DEFAULT 'cash', paid_on TEXT NOT NULL,
  user_id INTEGER, note TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE INDEX idx_payments_order ON payments(order_id);
CREATE INDEX idx_payments_date ON payments(paid_on);
CREATE TABLE workers (
  id INTEGER PRIMARY KEY, name TEXT NOT NULL, phone TEXT NOT NULL DEFAULT '', skill TEXT NOT NULL DEFAULT '',
  is_active INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE worker_rates (
  id INTEGER PRIMARY KEY, worker_id INTEGER NOT NULL REFERENCES workers(id) ON DELETE CASCADE,
  garment_type_id INTEGER NOT NULL REFERENCES garment_types(id) ON DELETE CASCADE, rate REAL NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL, UNIQUE(worker_id, garment_type_id));
CREATE TABLE work_assignments (
  id INTEGER PRIMARY KEY, order_item_id INTEGER NOT NULL REFERENCES order_items(id) ON DELETE CASCADE,
  worker_id INTEGER NOT NULL REFERENCES workers(id), task TEXT NOT NULL DEFAULT '',
  qty INTEGER NOT NULL DEFAULT 1, rate REAL NOT NULL DEFAULT 0, amount REAL NOT NULL DEFAULT 0,
  assigned_on TEXT NOT NULL, done_on TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE INDEX idx_assign_worker ON work_assignments(worker_id, done_on);
CREATE INDEX idx_assign_item ON work_assignments(order_item_id);
CREATE TABLE worker_payments (
  id INTEGER PRIMARY KEY, worker_id INTEGER NOT NULL REFERENCES workers(id),
  amount REAL NOT NULL, kind TEXT NOT NULL CHECK (kind IN ('payment','advance')), paid_on TEXT NOT NULL,
  note TEXT NOT NULL DEFAULT '', user_id INTEGER, created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE expense_categories (
  id INTEGER PRIMARY KEY, name_ur TEXT NOT NULL, name_en TEXT NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0, is_active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE expenses (
  id INTEGER PRIMARY KEY, category_id INTEGER NOT NULL REFERENCES expense_categories(id),
  amount REAL NOT NULL, spent_on TEXT NOT NULL, notes TEXT NOT NULL DEFAULT '', user_id INTEGER,
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE INDEX idx_expenses_date ON expenses(spent_on);
CREATE TABLE license (
  id INTEGER PRIMARY KEY CHECK (id = 1), machine_code TEXT NOT NULL DEFAULT '', license_key TEXT NOT NULL DEFAULT '',
  type TEXT NOT NULL DEFAULT '', shop_name TEXT NOT NULL DEFAULT '', issued_on TEXT NOT NULL DEFAULT '',
  expires_on TEXT NOT NULL DEFAULT '', trial_started_on TEXT NOT NULL DEFAULT '', last_seen_on TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE audit_log (
  id INTEGER PRIMARY KEY, user_id INTEGER, action TEXT NOT NULL, table_name TEXT NOT NULL DEFAULT '',
  row_id INTEGER, details TEXT NOT NULL DEFAULT '', at TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE INDEX idx_audit_at ON audit_log(at);
`

// ---------- small helpers ----------

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func clean(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

func cleanLine(s string, max int) string { return clean(strings.ReplaceAll(s, "\n", " "), max) }

// validDate accepts "" or YYYY-MM-DD.
func validDate(d string) bool {
	if d == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

func money(v float64) (float64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1e9 {
		return 0, uerr("err_amount")
	}
	return round2(v), nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Audit records who changed what. Errors are ignored on purpose: a failed
// log line must never block the shop's work.
func (s *Store) Audit(ctx context.Context, userID int64, action, table string, rowID int64, details string) {
	now := s.stamp()
	_, _ = s.DB.ExecContext(ctx, `INSERT INTO audit_log(user_id,action,table_name,row_id,details,at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
		userID, action, table, rowID, cleanLine(details, 300), now, now, now)
}

// AuditRow is one line of the change log.
type AuditRow struct {
	ID       int64  `json:"id"`
	UserName string `json:"user_name"`
	Action   string `json:"action"`
	Table    string `json:"table"`
	RowID    int64  `json:"row_id"`
	Details  string `json:"details"`
	At       string `json:"at"`
}

// AuditList returns the latest change log lines.
func (s *Store) AuditList(ctx context.Context, limit int) ([]AuditRow, error) {
	if limit <= 0 || limit > 1000 {
		limit = 300
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, COALESCE(u.name,''), a.action, a.table_name, COALESCE(a.row_id,0), a.details, a.at
		FROM audit_log a LEFT JOIN users u ON u.id=a.user_id ORDER BY a.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditRow{}
	for rows.Next() {
		var r AuditRow
		if err := rows.Scan(&r.ID, &r.UserName, &r.Action, &r.Table, &r.RowID, &r.Details, &r.At); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func parseStamp(v string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02 15:04:05", v, time.Local)
}
