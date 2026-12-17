package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// Customer is a shop customer.
type Customer struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Phone     string  `json:"phone"`
	Address   string  `json:"address"`
	Notes     string  `json:"notes"`
	CreatedAt string  `json:"created_at"`
	Orders    int     `json:"orders"`
	Balance   float64 `json:"balance"`
}

// Measurement is one saved set of measurements for a garment type.
type Measurement struct {
	ID            int64             `json:"id"`
	CustomerID    int64             `json:"customer_id"`
	GarmentTypeID int64             `json:"garment_type_id"`
	Values        map[string]string `json:"values"`
	TakenOn       string            `json:"taken_on"`
	Notes         string            `json:"notes"`
}

func normPhone(p string) string {
	p = cleanLine(p, 30)
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r == '+':
			return r
		case r >= '۰' && r <= '۹': // Urdu digits
			return '0' + (r - '۰')
		case r >= '٠' && r <= '٩':
			return '0' + (r - '٠')
		}
		return -1
	}, p)
}

const customerCols = `c.id,c.name,c.phone,c.address,c.notes,c.created_at,
 (SELECT COUNT(*) FROM orders o WHERE o.customer_id=c.id AND o.status<>'cancelled'),
 COALESCE((SELECT SUM(o.total) FROM orders o WHERE o.customer_id=c.id AND o.status<>'cancelled'),0)
 - COALESCE((SELECT SUM(p.amount) FROM payments p JOIN orders o ON o.id=p.order_id WHERE o.customer_id=c.id AND o.status<>'cancelled'),0)`

func scanCustomer(sc interface{ Scan(...any) error }) (Customer, error) {
	var c Customer
	err := sc.Scan(&c.ID, &c.Name, &c.Phone, &c.Address, &c.Notes, &c.CreatedAt, &c.Orders, &c.Balance)
	c.Balance = round2(c.Balance)
	return c, err
}

// Customers searches by name, phone or order number. Empty q lists the latest.
func (s *Store) Customers(ctx context.Context, q string, limit int) ([]Customer, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q = cleanLine(q, 60)
	var rows *sql.Rows
	var err error
	if q == "" {
		rows, err = s.DB.QueryContext(ctx, `SELECT `+customerCols+` FROM customers c ORDER BY c.id DESC LIMIT ?`, limit)
	} else {
		like := "%" + strings.NewReplacer("%", "", "_", "").Replace(q) + "%"
		phone := normPhone(q)
		phoneLike := "\x00"
		if len(phone) >= 3 {
			phoneLike = "%" + phone + "%"
		}
		orderNo, _ := strconv.ParseInt(phone, 10, 64)
		rows, err = s.DB.QueryContext(ctx, `SELECT `+customerCols+` FROM customers c
			WHERE c.name LIKE ? OR c.phone LIKE ? OR c.id IN (SELECT customer_id FROM orders WHERE order_no=?)
			ORDER BY c.name LIMIT ?`, like, phoneLike, orderNo, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Customer{}
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetCustomer loads one customer.
func (s *Store) GetCustomer(ctx context.Context, id int64) (*Customer, error) {
	c, err := scanCustomer(s.DB.QueryRowContext(ctx, `SELECT `+customerCols+` FROM customers c WHERE c.id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// SaveCustomer adds or edits a customer.
func (s *Store) SaveCustomer(ctx context.Context, c Customer) (int64, error) {
	c.Name = cleanLine(c.Name, 80)
	c.Phone = normPhone(c.Phone)
	c.Address = clean(c.Address, 300)
	c.Notes = clean(c.Notes, 500)
	if c.Name == "" {
		return 0, uerr("err_name_required")
	}
	now := s.stamp()
	if c.ID == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO customers(name,phone,address,notes,created_at,updated_at) VALUES(?,?,?,?,?,?)`, c.Name, c.Phone, c.Address, c.Notes, now, now)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE customers SET name=?,phone=?,address=?,notes=?,updated_at=? WHERE id=?`, c.Name, c.Phone, c.Address, c.Notes, now, c.ID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrNotFound
	}
	return c.ID, nil
}

// DeleteCustomer removes a customer who has no orders.
func (s *Store) DeleteCustomer(ctx context.Context, id int64) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE customer_id=?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return uerr("err_customer_has_orders")
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM customers WHERE id=?`, id)
	return err
}

// FindCustomersByPhone returns customers whose phone matches exactly
// (used to warn about duplicates on the New Order screen).
func (s *Store) FindCustomersByPhone(ctx context.Context, phone string) ([]Customer, error) {
	p := normPhone(phone)
	if len(p) < 5 {
		return []Customer{}, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+customerCols+` FROM customers c WHERE c.phone=? ORDER BY c.id`, p)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Customer{}
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---------- measurements ----------

func cleanValues(in map[string]string) (string, error) {
	out := map[string]string{}
	for k, v := range in {
		if _, err := strconv.ParseInt(k, 10, 64); err != nil {
			continue
		}
		v = cleanLine(v, 20)
		if v != "" {
			out[k] = v
		}
	}
	if len(out) > 80 {
		return "", uerr("err_too_many")
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// SaveMeasurement stores a new set of measurements (old sets stay as history).
func (s *Store) SaveMeasurement(ctx context.Context, m Measurement) (int64, error) {
	if m.CustomerID == 0 || m.GarmentTypeID == 0 {
		return 0, uerr("err_missing")
	}
	if m.TakenOn == "" {
		m.TakenOn = s.today()
	}
	if !validDate(m.TakenOn) {
		return 0, uerr("err_date")
	}
	vals, err := cleanValues(m.Values)
	if err != nil {
		return 0, err
	}
	now := s.stamp()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO measurements(customer_id,garment_type_id,values_json,taken_on,notes,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`,
		m.CustomerID, m.GarmentTypeID, vals, m.TakenOn, clean(m.Notes, 300), now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Measurements returns a customer's measurement history, newest first.
func (s *Store) Measurements(ctx context.Context, customerID int64) ([]Measurement, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,customer_id,garment_type_id,values_json,taken_on,notes FROM measurements WHERE customer_id=? ORDER BY taken_on DESC, id DESC`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Measurement{}
	for rows.Next() {
		var m Measurement
		var js string
		if err := rows.Scan(&m.ID, &m.CustomerID, &m.GarmentTypeID, &js, &m.TakenOn, &m.Notes); err != nil {
			return nil, err
		}
		m.Values = map[string]string{}
		_ = json.Unmarshal([]byte(js), &m.Values)
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteMeasurement removes one saved set.
func (s *Store) DeleteMeasurement(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM measurements WHERE id=?`, id)
	return err
}
