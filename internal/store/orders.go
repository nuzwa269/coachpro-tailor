package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MeasureValue is a copy of one measurement saved inside an order item, so
// old slips never change when the customer's measurements change later.
type MeasureValue struct {
	FieldID int64  `json:"field_id"`
	NameUr  string `json:"name_ur"`
	NameEn  string `json:"name_en"`
	Unit    string `json:"unit"`
	Value   string `json:"value"`
}

// DesignValue is a copy of one chosen design option.
type DesignValue struct {
	OptionID int64   `json:"option_id"`
	GroupUr  string  `json:"group_ur"`
	GroupEn  string  `json:"group_en"`
	NameUr   string  `json:"name_ur"`
	NameEn   string  `json:"name_en"`
	Extra    float64 `json:"extra_price"`
}

// Assignment is a piece of work given to a worker.
type Assignment struct {
	ID          int64   `json:"id"`
	OrderItemID int64   `json:"order_item_id"`
	WorkerID    int64   `json:"worker_id"`
	WorkerName  string  `json:"worker_name"`
	Task        string  `json:"task"`
	Qty         int     `json:"qty"`
	Rate        float64 `json:"rate"`
	Amount      float64 `json:"amount"`
	AssignedOn  string  `json:"assigned_on"`
	DoneOn      string  `json:"done_on"`
	// Filled in for worker ledgers:
	OrderNo   int64  `json:"order_no,omitempty"`
	GarmentUr string `json:"garment_ur,omitempty"`
	GarmentEn string `json:"garment_en,omitempty"`
}

// Item is one garment in an order.
type Item struct {
	ID            int64          `json:"id"`
	OrderID       int64          `json:"order_id"`
	GarmentTypeID int64          `json:"garment_type_id"`
	GarmentUr     string         `json:"garment_ur"`
	GarmentEn     string         `json:"garment_en"`
	Qty           int            `json:"qty"`
	Rate          float64        `json:"rate"`
	DesignExtra   float64        `json:"design_extra"`
	Amount        float64        `json:"amount"`
	Measurements  []MeasureValue `json:"measurements"`
	Design        []DesignValue  `json:"design"`
	FabricSource  string         `json:"fabric_source"`
	FabricNote    string         `json:"fabric_note"`
	StageID       int64          `json:"stage_id"`
	StageFinal    bool           `json:"stage_final"`
	HasPhoto      bool           `json:"has_photo"`
	Notes         string         `json:"notes"`
	Assignments   []Assignment   `json:"assignments"`
}

// Payment is money received against an order.
type Payment struct {
	ID       int64   `json:"id"`
	OrderID  int64   `json:"order_id"`
	Amount   float64 `json:"amount"`
	Method   string  `json:"method"`
	PaidOn   string  `json:"paid_on"`
	Note     string  `json:"note"`
	UserName string  `json:"user_name"`
	OrderNo  int64   `json:"order_no,omitempty"`
	Customer string  `json:"customer,omitempty"`
}

// Order is an order with everything on it.
type Order struct {
	ID          int64     `json:"id"`
	OrderNo     int64     `json:"order_no"`
	CustomerID  int64     `json:"customer_id"`
	Customer    *Customer `json:"customer,omitempty"`
	CustName    string    `json:"customer_name"`
	CustPhone   string    `json:"customer_phone"`
	BookedOn    string    `json:"booked_on"`
	TrialOn     string    `json:"trial_on"`
	DueOn       string    `json:"due_on"`
	Discount    float64   `json:"discount"`
	UrgentFee   float64   `json:"urgent_fee"`
	Total       float64   `json:"total"`
	Paid        float64   `json:"paid"`
	Balance     float64   `json:"balance"`
	Status      string    `json:"status"`
	DeliveredOn string    `json:"delivered_on"`
	Notes       string    `json:"notes"`
	ItemsCount  int       `json:"items_count"`
	ReadyCount  int       `json:"ready_count"`
	Items       []Item    `json:"items,omitempty"`
	Payments    []Payment `json:"payments,omitempty"`
	BookedBy    string    `json:"booked_by"`
	Summary     string    `json:"summary"`
}

// ItemInput is one garment on the New Order / Edit Order form.
type ItemInput struct {
	ID            int64             `json:"id"`
	GarmentTypeID int64             `json:"garment_type_id"`
	Qty           int               `json:"qty"`
	Rate          float64           `json:"rate"`
	OptionIDs     []int64           `json:"option_ids"`
	Values        map[string]string `json:"values"`
	FabricSource  string            `json:"fabric_source"`
	FabricNote    string            `json:"fabric_note"`
	Notes         string            `json:"notes"`
	Photo         string            `json:"photo"`        // data URL of a new sample photo
	RemovePhoto   bool              `json:"remove_photo"` // drop the existing photo
}

// OrderInput is the New Order / Edit Order form.
type OrderInput struct {
	ID               int64       `json:"id"`
	CustomerID       int64       `json:"customer_id"`
	BookedOn         string      `json:"booked_on"`
	TrialOn          string      `json:"trial_on"`
	DueOn            string      `json:"due_on"`
	Discount         float64     `json:"discount"`
	UrgentFee        float64     `json:"urgent_fee"`
	Notes            string      `json:"notes"`
	Advance          float64     `json:"advance"`
	AdvanceMethod    string      `json:"advance_method"`
	SaveMeasurements bool        `json:"save_measurements"`
	Items            []ItemInput `json:"items"`
}

var payMethods = map[string]bool{"cash": true, "bank": true, "wallet": true, "card": true, "other": true}

// PhotoDir is where sample photos are kept (set by the app at start-up).
func (s *Store) photoDir() string { return filepath.Join(filepath.Dir(s.Path), "photos") }

func (s *Store) savePhoto(dataURL string) (string, error) {
	var b64 string
	switch {
	case strings.HasPrefix(dataURL, "data:image/jpeg;base64,"):
		b64 = strings.TrimPrefix(dataURL, "data:image/jpeg;base64,")
	case strings.HasPrefix(dataURL, "data:image/png;base64,"):
		b64 = strings.TrimPrefix(dataURL, "data:image/png;base64,")
	default:
		return "", uerr("err_photo")
	}
	if len(b64) > 4_000_000 {
		return "", uerr("err_photo_big")
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", uerr("err_photo")
	}
	ext := ".jpg"
	if len(data) > 8 && string(data[1:4]) == "PNG" {
		ext = ".png"
	} else if len(data) < 3 || data[0] != 0xFF || data[1] != 0xD8 {
		return "", uerr("err_photo")
	}
	if err := os.MkdirAll(s.photoDir(), 0o700); err != nil {
		return "", err
	}
	rnd := make([]byte, 12)
	if _, err := rand.Read(rnd); err != nil {
		return "", err
	}
	name := hex.EncodeToString(rnd) + ext
	return name, os.WriteFile(filepath.Join(s.photoDir(), name), data, 0o600)
}

// Photo returns an item's sample photo as a data URL.
func (s *Store) Photo(ctx context.Context, itemID int64) (string, error) {
	var name string
	if err := s.DB.QueryRowContext(ctx, `SELECT photo_path FROM order_items WHERE id=?`, itemID).Scan(&name); err != nil {
		return "", err
	}
	if name == "" || name != filepath.Base(name) {
		return "", nil
	}
	b, err := os.ReadFile(filepath.Join(s.photoDir(), name))
	if err != nil {
		return "", nil
	}
	mime := "image/jpeg"
	if strings.HasSuffix(name, ".png") {
		mime = "image/png"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}

func (s *Store) removePhoto(name string) {
	if name != "" && name == filepath.Base(name) {
		_ = os.Remove(filepath.Join(s.photoDir(), name))
	}
}

func addDays(d string, n int) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

type builtItem struct {
	in          ItemInput
	garUr       string
	garEn       string
	rate, extra float64
	amount      float64
	measJSON    string
	designJSON  string
	values      map[string]string
}

// buildItem checks one item and makes its measurement and design copies.
func (s *Store) buildItem(ctx context.Context, tx *sql.Tx, in ItemInput) (*builtItem, error) {
	b := &builtItem{in: in}
	var active int
	err := tx.QueryRowContext(ctx, `SELECT name_ur,name_en,is_active FROM garment_types WHERE id=?`, in.GarmentTypeID).Scan(&b.garUr, &b.garEn, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, uerr("err_garment")
	}
	if err != nil {
		return nil, err
	}
	if in.Qty < 1 || in.Qty > 999 {
		return nil, uerr("err_qty")
	}
	if b.rate, err = money(in.Rate); err != nil {
		return nil, err
	}
	// measurement copy, in the garment's box order
	rows, err := tx.QueryContext(ctx, `SELECT id,name_ur,name_en,unit FROM measurement_fields WHERE garment_type_id=? AND is_active=1 ORDER BY sort_order,id`, in.GarmentTypeID)
	if err != nil {
		return nil, err
	}
	meas := []MeasureValue{}
	b.values = map[string]string{}
	for rows.Next() {
		var m MeasureValue
		if err := rows.Scan(&m.FieldID, &m.NameUr, &m.NameEn, &m.Unit); err != nil {
			rows.Close()
			return nil, err
		}
		m.Value = cleanLine(in.Values[strconv.FormatInt(m.FieldID, 10)], 20)
		if m.Value != "" {
			b.values[strconv.FormatInt(m.FieldID, 10)] = m.Value
		}
		meas = append(meas, m)
	}
	rows.Close()
	mj, _ := json.Marshal(meas)
	b.measJSON = string(mj)
	// design copy
	design := []DesignValue{}
	seen := map[int64]bool{}
	for _, oid := range in.OptionIDs {
		if seen[oid] {
			continue
		}
		seen[oid] = true
		var d DesignValue
		err := tx.QueryRowContext(ctx, `SELECT id,group_ur,group_en,name_ur,name_en,extra_price FROM design_options WHERE id=? AND garment_type_id=? AND is_active=1`, oid, in.GarmentTypeID).
			Scan(&d.OptionID, &d.GroupUr, &d.GroupEn, &d.NameUr, &d.NameEn, &d.Extra)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		b.extra += d.Extra
		design = append(design, d)
	}
	b.extra = round2(b.extra)
	dj, _ := json.Marshal(design)
	b.designJSON = string(dj)
	b.amount = round2(float64(in.Qty) * (b.rate + b.extra))
	if in.FabricSource != "shop" {
		b.in.FabricSource = "customer"
	}
	return b, nil
}

func (s *Store) nextOrderNo(ctx context.Context, tx *sql.Tx) (int64, error) {
	var maxNo sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT MAX(order_no) FROM orders`).Scan(&maxNo); err != nil {
		return 0, err
	}
	start := int64(1001)
	var v string
	if err := tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='receipt_start'`).Scan(&v); err == nil {
		if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n > 0 {
			start = n
		}
	}
	if !maxNo.Valid || maxNo.Int64+1 < start {
		return start, nil
	}
	return maxNo.Int64 + 1, nil
}

func (s *Store) firstStage(ctx context.Context, tx *sql.Tx) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM order_stages WHERE is_active=1 ORDER BY sort_order,id LIMIT 1`).Scan(&id)
	return id, err
}

func (s *Store) checkOrderHeader(in *OrderInput) error {
	if in.BookedOn == "" {
		in.BookedOn = s.today()
	}
	if !validDate(in.BookedOn) || !validDate(in.TrialOn) || !validDate(in.DueOn) {
		return uerr("err_date")
	}
	if in.DueOn != "" && in.DueOn < in.BookedOn {
		return uerr("err_due_before_booking")
	}
	var err error
	if in.Discount, err = money(in.Discount); err != nil {
		return err
	}
	if in.UrgentFee, err = money(in.UrgentFee); err != nil {
		return err
	}
	if in.Advance, err = money(in.Advance); err != nil {
		return err
	}
	if !payMethods[in.AdvanceMethod] {
		in.AdvanceMethod = "cash"
	}
	if len(in.Items) == 0 {
		return uerr("err_no_items")
	}
	if len(in.Items) > 50 {
		return uerr("err_too_many")
	}
	return nil
}

// CreateOrder books a new order and returns its id and order number.
func (s *Store) CreateOrder(ctx context.Context, userID int64, in OrderInput) (int64, int64, error) {
	if err := s.checkOrderHeader(&in); err != nil {
		return 0, 0, err
	}
	if in.CustomerID == 0 {
		return 0, 0, uerr("err_customer_required")
	}
	if _, err := s.GetCustomer(ctx, in.CustomerID); err != nil {
		return 0, 0, uerr("err_customer_required")
	}
	// Photos are written before the transaction; clean them up on failure.
	photos := make([]string, len(in.Items))
	ok := false
	defer func() {
		if !ok {
			for _, p := range photos {
				s.removePhoto(p)
			}
		}
	}()
	for i, it := range in.Items {
		if it.Photo != "" {
			p, err := s.savePhoto(it.Photo)
			if err != nil {
				return 0, 0, err
			}
			photos[i] = p
		}
	}
	deliveryDays := s.SettingInt(ctx, "delivery_days", 7)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	built := []*builtItem{}
	sum := 0.0
	maxDays := 0
	for _, it := range in.Items {
		b, err := s.buildItem(ctx, tx, it)
		if err != nil {
			return 0, 0, err
		}
		built = append(built, b)
		sum += b.amount
		var days int
		_ = tx.QueryRowContext(ctx, `SELECT default_days FROM garment_types WHERE id=?`, it.GarmentTypeID).Scan(&days)
		if days > maxDays {
			maxDays = days
		}
	}
	if in.DueOn == "" {
		if maxDays == 0 {
			maxDays = deliveryDays
		}
		in.DueOn = addDays(in.BookedOn, maxDays)
	}
	total := round2(sum + in.UrgentFee - in.Discount)
	if total < 0 {
		return 0, 0, uerr("err_discount_too_big")
	}
	if in.Advance > total {
		return 0, 0, uerr("err_advance_too_big")
	}
	no, err := s.nextOrderNo(ctx, tx)
	if err != nil {
		return 0, 0, err
	}
	stage, err := s.firstStage(ctx, tx)
	if err != nil {
		return 0, 0, err
	}
	now := s.stamp()
	res, err := tx.ExecContext(ctx, `INSERT INTO orders(order_no,customer_id,booked_on,trial_on,due_on,discount,urgent_fee,total,status,notes,user_id,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,'open',?,?,?,?)`, no, in.CustomerID, in.BookedOn, in.TrialOn, in.DueOn, in.Discount, in.UrgentFee, total, clean(in.Notes, 500), userID, now, now)
	if err != nil {
		return 0, 0, err
	}
	oid, _ := res.LastInsertId()
	for i, b := range built {
		if _, err := tx.ExecContext(ctx, `INSERT INTO order_items(order_id,garment_type_id,garment_ur,garment_en,qty,rate,design_extra,amount,measurement_json,design_json,fabric_source,fabric_note,stage_id,photo_path,notes,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, oid, b.in.GarmentTypeID, b.garUr, b.garEn, b.in.Qty, b.rate, b.extra, b.amount, b.measJSON, b.designJSON,
			b.in.FabricSource, cleanLine(b.in.FabricNote, 120), stage, photos[i], clean(b.in.Notes, 300), now, now); err != nil {
			return 0, 0, err
		}
		if in.SaveMeasurements && len(b.values) > 0 {
			vj, _ := json.Marshal(b.values)
			var last string
			_ = tx.QueryRowContext(ctx, `SELECT values_json FROM measurements WHERE customer_id=? AND garment_type_id=? ORDER BY taken_on DESC, id DESC LIMIT 1`, in.CustomerID, b.in.GarmentTypeID).Scan(&last)
			if !sameValues(last, b.values) {
				if _, err := tx.ExecContext(ctx, `INSERT INTO measurements(customer_id,garment_type_id,values_json,taken_on,notes,created_at,updated_at) VALUES(?,?,?,?,'',?,?)`,
					in.CustomerID, b.in.GarmentTypeID, string(vj), in.BookedOn, now, now); err != nil {
					return 0, 0, err
				}
			}
		}
	}
	if in.Advance > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO payments(order_id,amount,method,paid_on,user_id,note,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
			oid, in.Advance, in.AdvanceMethod, in.BookedOn, userID, "advance", now, now); err != nil {
			return 0, 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	ok = true
	return oid, no, nil
}

func sameValues(js string, v map[string]string) bool {
	if js == "" {
		return false
	}
	var old map[string]string
	if json.Unmarshal([]byte(js), &old) != nil || len(old) != len(v) {
		return false
	}
	for k, x := range v {
		if old[k] != x {
			return false
		}
	}
	return true
}

// UpdateOrder edits an open order: dates, money and items. Items keep their
// stage and work. An item with finished work cannot be removed.
func (s *Store) UpdateOrder(ctx context.Context, in OrderInput) error {
	if err := s.checkOrderHeader(&in); err != nil {
		return err
	}
	var status string
	var custID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT status,customer_id FROM orders WHERE id=?`, in.ID).Scan(&status, &custID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status != "open" {
		return uerr("err_order_closed")
	}
	if in.CustomerID == 0 {
		in.CustomerID = custID
	}
	if _, err := s.GetCustomer(ctx, in.CustomerID); err != nil {
		return uerr("err_customer_required")
	}
	newPhotos := map[int]string{}
	ok := false
	defer func() {
		if !ok {
			for _, p := range newPhotos {
				s.removePhoto(p)
			}
		}
	}()
	for i, it := range in.Items {
		if it.Photo != "" {
			p, err := s.savePhoto(it.Photo)
			if err != nil {
				return err
			}
			newPhotos[i] = p
		}
	}
	deliveryDays := s.SettingInt(ctx, "delivery_days", 7)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.stamp()
	stage, err := s.firstStage(ctx, tx)
	if err != nil {
		return err
	}
	keep := []string{}
	oldPhotos := []string{}
	sum := 0.0
	for i, it := range in.Items {
		b, err := s.buildItem(ctx, tx, it)
		if err != nil {
			return err
		}
		sum += b.amount
		if it.ID != 0 {
			var oldPhoto string
			err := tx.QueryRowContext(ctx, `SELECT photo_path FROM order_items WHERE id=? AND order_id=?`, it.ID, in.ID).Scan(&oldPhoto)
			if errors.Is(err, sql.ErrNoRows) {
				return uerr("err_missing")
			}
			if err != nil {
				return err
			}
			photo := oldPhoto
			if p, ok := newPhotos[i]; ok {
				photo = p
				oldPhotos = append(oldPhotos, oldPhoto)
			} else if it.RemovePhoto {
				photo = ""
				oldPhotos = append(oldPhotos, oldPhoto)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE order_items SET garment_type_id=?,garment_ur=?,garment_en=?,qty=?,rate=?,design_extra=?,amount=?,measurement_json=?,design_json=?,fabric_source=?,fabric_note=?,photo_path=?,notes=?,updated_at=? WHERE id=?`,
				b.in.GarmentTypeID, b.garUr, b.garEn, b.in.Qty, b.rate, b.extra, b.amount, b.measJSON, b.designJSON, b.in.FabricSource, cleanLine(b.in.FabricNote, 120), photo, clean(b.in.Notes, 300), now, it.ID); err != nil {
				return err
			}
			keep = append(keep, strconv.FormatInt(it.ID, 10))
		} else {
			res, err := tx.ExecContext(ctx, `INSERT INTO order_items(order_id,garment_type_id,garment_ur,garment_en,qty,rate,design_extra,amount,measurement_json,design_json,fabric_source,fabric_note,stage_id,photo_path,notes,created_at,updated_at)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, in.ID, b.in.GarmentTypeID, b.garUr, b.garEn, b.in.Qty, b.rate, b.extra, b.amount, b.measJSON, b.designJSON,
				b.in.FabricSource, cleanLine(b.in.FabricNote, 120), stage, newPhotos[i], clean(b.in.Notes, 300), now, now)
			if err != nil {
				return err
			}
			nid, _ := res.LastInsertId()
			keep = append(keep, strconv.FormatInt(nid, 10))
		}
	}
	in2 := strings.Join(keep, ",")
	var doneWork int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM work_assignments WHERE done_on<>'' AND order_item_id IN (SELECT id FROM order_items WHERE order_id=? AND id NOT IN (`+in2+`))`, in.ID).Scan(&doneWork); err != nil {
		return err
	}
	if doneWork > 0 {
		return uerr("err_item_has_work")
	}
	rows, err := tx.QueryContext(ctx, `SELECT photo_path FROM order_items WHERE order_id=? AND id NOT IN (`+in2+`)`, in.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var p string
		_ = rows.Scan(&p)
		oldPhotos = append(oldPhotos, p)
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, `DELETE FROM order_items WHERE order_id=? AND id NOT IN (`+in2+`)`, in.ID); err != nil {
		return err
	}
	total := round2(sum + in.UrgentFee - in.Discount)
	if total < 0 {
		return uerr("err_discount_too_big")
	}
	if in.DueOn == "" {
		in.DueOn = addDays(in.BookedOn, deliveryDays)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET customer_id=?,booked_on=?,trial_on=?,due_on=?,discount=?,urgent_fee=?,total=?,notes=?,updated_at=? WHERE id=?`,
		in.CustomerID, in.BookedOn, in.TrialOn, in.DueOn, in.Discount, in.UrgentFee, total, clean(in.Notes, 500), now, in.ID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	ok = true
	for _, p := range oldPhotos {
		s.removePhoto(p)
	}
	return nil
}

const orderCols = `o.id,o.order_no,o.customer_id,c.name,c.phone,o.booked_on,o.trial_on,o.due_on,o.discount,o.urgent_fee,o.total,
 COALESCE((SELECT SUM(amount) FROM payments p WHERE p.order_id=o.id),0),
 o.status,o.delivered_on,o.notes,
 (SELECT COUNT(*) FROM order_items i WHERE i.order_id=o.id),
 (SELECT COUNT(*) FROM order_items i JOIN order_stages st ON st.id=i.stage_id WHERE i.order_id=o.id AND st.is_final=1),
 COALESCE((SELECT name FROM users u WHERE u.id=o.user_id),''),
 COALESCE((SELECT group_concat(garment_ur || '|' || garment_en || '|' || qty, ';') FROM order_items i WHERE i.order_id=o.id),'')`

func scanOrder(sc interface{ Scan(...any) error }) (Order, error) {
	var o Order
	err := sc.Scan(&o.ID, &o.OrderNo, &o.CustomerID, &o.CustName, &o.CustPhone, &o.BookedOn, &o.TrialOn, &o.DueOn, &o.Discount, &o.UrgentFee,
		&o.Total, &o.Paid, &o.Status, &o.DeliveredOn, &o.Notes, &o.ItemsCount, &o.ReadyCount, &o.BookedBy, &o.Summary)
	o.Paid = round2(o.Paid)
	o.Balance = round2(o.Total - o.Paid)
	if o.Status == "cancelled" {
		o.Balance = 0
	}
	return o, err
}

// GetOrder loads an order with items, work and payments.
func (s *Store) GetOrder(ctx context.Context, id int64) (*Order, error) {
	o, err := scanOrder(s.DB.QueryRowContext(ctx, `SELECT `+orderCols+` FROM orders o JOIN customers c ON c.id=o.customer_id WHERE o.id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if o.Customer, err = s.GetCustomer(ctx, o.CustomerID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id,i.order_id,i.garment_type_id,i.garment_ur,i.garment_en,i.qty,i.rate,i.design_extra,i.amount,i.measurement_json,i.design_json,
		i.fabric_source,i.fabric_note,COALESCE(i.stage_id,0),COALESCE(st.is_final,0),i.photo_path,i.notes
		FROM order_items i LEFT JOIN order_stages st ON st.id=i.stage_id WHERE i.order_id=? ORDER BY i.id`, id)
	if err != nil {
		return nil, err
	}
	o.Items = []Item{}
	idx := map[int64]int{}
	for rows.Next() {
		var it Item
		var mj, dj, photo string
		var fin int
		if err := rows.Scan(&it.ID, &it.OrderID, &it.GarmentTypeID, &it.GarmentUr, &it.GarmentEn, &it.Qty, &it.Rate, &it.DesignExtra, &it.Amount, &mj, &dj,
			&it.FabricSource, &it.FabricNote, &it.StageID, &fin, &photo, &it.Notes); err != nil {
			rows.Close()
			return nil, err
		}
		it.StageFinal = fin == 1
		it.HasPhoto = photo != ""
		it.Measurements, it.Design, it.Assignments = []MeasureValue{}, []DesignValue{}, []Assignment{}
		_ = json.Unmarshal([]byte(mj), &it.Measurements)
		_ = json.Unmarshal([]byte(dj), &it.Design)
		idx[it.ID] = len(o.Items)
		o.Items = append(o.Items, it)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT a.id,a.order_item_id,a.worker_id,w.name,a.task,a.qty,a.rate,a.amount,a.assigned_on,a.done_on
		FROM work_assignments a JOIN workers w ON w.id=a.worker_id JOIN order_items i ON i.id=a.order_item_id WHERE i.order_id=? ORDER BY a.id`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a Assignment
		if err := rows.Scan(&a.ID, &a.OrderItemID, &a.WorkerID, &a.WorkerName, &a.Task, &a.Qty, &a.Rate, &a.Amount, &a.AssignedOn, &a.DoneOn); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := idx[a.OrderItemID]; ok {
			o.Items[i].Assignments = append(o.Items[i].Assignments, a)
		}
	}
	rows.Close()
	if o.Payments, err = s.payments(ctx, `WHERE p.order_id=?`, id); err != nil {
		return nil, err
	}
	return &o, nil
}

func (s *Store) payments(ctx context.Context, where string, args ...any) ([]Payment, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id,p.order_id,p.amount,p.method,p.paid_on,p.note,COALESCE(u.name,''),o.order_no,c.name
		FROM payments p JOIN orders o ON o.id=p.order_id JOIN customers c ON c.id=o.customer_id LEFT JOIN users u ON u.id=p.user_id `+where+` ORDER BY p.paid_on, p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Payment{}
	for rows.Next() {
		var p Payment
		if err := rows.Scan(&p.ID, &p.OrderID, &p.Amount, &p.Method, &p.PaidOn, &p.Note, &p.UserName, &p.OrderNo, &p.Customer); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// OrderFilter selects orders for the Orders list.
type OrderFilter struct {
	Q          string `json:"q"`
	Status     string `json:"status"` // all, open, ready, late, due_today, delivered, cancelled, unpaid
	From       string `json:"from"`
	To         string `json:"to"`
	CustomerID int64  `json:"customer_id"`
	Limit      int    `json:"limit"`
}

// Orders lists orders matching a filter.
func (s *Store) Orders(ctx context.Context, f OrderFilter) ([]Order, error) {
	where := []string{"1=1"}
	args := []any{}
	today := s.today()
	switch f.Status {
	case "open":
		where = append(where, "o.status='open'")
	case "ready":
		where = append(where, "o.status='open' AND NOT EXISTS (SELECT 1 FROM order_items i LEFT JOIN order_stages st ON st.id=i.stage_id WHERE i.order_id=o.id AND COALESCE(st.is_final,0)=0)")
	case "late":
		where = append(where, "o.status='open' AND o.due_on<>'' AND o.due_on<?")
		args = append(args, today)
	case "due_today":
		where = append(where, "o.status='open' AND o.due_on=?")
		args = append(args, today)
	case "trial_today":
		where = append(where, "o.status='open' AND o.trial_on=?")
		args = append(args, today)
	case "delivered":
		where = append(where, "o.status='delivered'")
	case "cancelled":
		where = append(where, "o.status='cancelled'")
	case "unpaid":
		where = append(where, "o.status<>'cancelled' AND o.total > COALESCE((SELECT SUM(amount) FROM payments p WHERE p.order_id=o.id),0) + 0.004")
	}
	if f.CustomerID != 0 {
		where = append(where, "o.customer_id=?")
		args = append(args, f.CustomerID)
	}
	if validDate(f.From) && f.From != "" {
		where = append(where, "o.booked_on>=?")
		args = append(args, f.From)
	}
	if validDate(f.To) && f.To != "" {
		where = append(where, "o.booked_on<=?")
		args = append(args, f.To)
	}
	if q := cleanLine(f.Q, 60); q != "" {
		like := "%" + strings.NewReplacer("%", "", "_", "").Replace(q) + "%"
		p := normPhone(q)
		no, _ := strconv.ParseInt(p, 10, 64)
		pl := "\x00"
		if len(p) >= 3 {
			pl = "%" + p + "%"
		}
		where = append(where, "(o.order_no=? OR c.name LIKE ? OR c.phone LIKE ?)")
		args = append(args, no, like, pl)
	}
	limit := f.Limit
	if limit <= 0 || limit > 2000 {
		limit = 300
	}
	args = append(args, limit)
	order := "o.order_no DESC"
	if f.Status == "open" || f.Status == "late" || f.Status == "ready" {
		order = "o.due_on, o.order_no"
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+orderCols+` FROM orders o JOIN customers c ON c.id=o.customer_id WHERE `+strings.Join(where, " AND ")+` ORDER BY `+order+` LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// OrderIDByNo finds an order by its receipt number.
func (s *Store) OrderIDByNo(ctx context.Context, no int64) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM orders WHERE order_no=?`, no).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

func (s *Store) orderStatus(ctx context.Context, id int64) (string, error) {
	var st string
	err := s.DB.QueryRowContext(ctx, `SELECT status FROM orders WHERE id=?`, id).Scan(&st)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return st, err
}

// SetItemStage moves one item to another stage.
func (s *Store) SetItemStage(ctx context.Context, itemID, stageID int64) error {
	var ok int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM order_stages WHERE id=? AND is_active=1`, stageID).Scan(&ok); err != nil {
		return err
	}
	if ok == 0 {
		return uerr("err_stage")
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE order_items SET stage_id=?, updated_at=? WHERE id=? AND order_id IN (SELECT id FROM orders WHERE status='open')`, stageID, s.stamp(), itemID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return uerr("err_order_closed")
	}
	return nil
}

// AddPayment records money received.
func (s *Store) AddPayment(ctx context.Context, userID int64, p Payment) (int64, error) {
	st, err := s.orderStatus(ctx, p.OrderID)
	if err != nil {
		return 0, err
	}
	if st == "cancelled" {
		return 0, uerr("err_order_closed")
	}
	if p.Amount, err = money(p.Amount); err != nil || p.Amount == 0 {
		return 0, uerr("err_amount")
	}
	if !payMethods[p.Method] {
		p.Method = "cash"
	}
	if p.PaidOn == "" {
		p.PaidOn = s.today()
	}
	if !validDate(p.PaidOn) {
		return 0, uerr("err_date")
	}
	now := s.stamp()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO payments(order_id,amount,method,paid_on,user_id,note,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
		p.OrderID, p.Amount, p.Method, p.PaidOn, userID, cleanLine(p.Note, 120), now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeletePayment removes a payment entered by mistake. Returns its order id.
func (s *Store) DeletePayment(ctx context.Context, id int64) (int64, error) {
	var oid int64
	if err := s.DB.QueryRowContext(ctx, `SELECT order_id FROM payments WHERE id=?`, id).Scan(&oid); err != nil {
		return 0, ErrNotFound
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM payments WHERE id=?`, id)
	return oid, err
}

// Deliver marks an order as handed over. When force is false it refuses
// if some items are not in a final stage yet.
func (s *Store) Deliver(ctx context.Context, id int64, on string, force bool) error {
	st, err := s.orderStatus(ctx, id)
	if err != nil {
		return err
	}
	if st != "open" {
		return uerr("err_order_closed")
	}
	if on == "" {
		on = s.today()
	}
	if !validDate(on) {
		return uerr("err_date")
	}
	if !force {
		var notReady int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM order_items i LEFT JOIN order_stages st ON st.id=i.stage_id WHERE i.order_id=? AND COALESCE(st.is_final,0)=0`, id).Scan(&notReady); err != nil {
			return err
		}
		if notReady > 0 {
			return uerr("err_not_ready")
		}
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE orders SET status='delivered', delivered_on=?, updated_at=? WHERE id=?`, on, s.stamp(), id)
	return err
}

// Reopen undoes a delivery or a cancellation.
func (s *Store) Reopen(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE orders SET status='open', delivered_on='', updated_at=? WHERE id=?`, s.stamp(), id)
	return err
}

// Cancel cancels an open order.
func (s *Store) Cancel(ctx context.Context, id int64) error {
	st, err := s.orderStatus(ctx, id)
	if err != nil {
		return err
	}
	if st != "open" {
		return uerr("err_order_closed")
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE orders SET status='cancelled', updated_at=? WHERE id=?`, s.stamp(), id)
	return err
}

// BoardItem is one card on the order board.
type BoardItem struct {
	ItemID    int64  `json:"item_id"`
	OrderID   int64  `json:"order_id"`
	OrderNo   int64  `json:"order_no"`
	Customer  string `json:"customer"`
	Phone     string `json:"phone"`
	GarmentUr string `json:"garment_ur"`
	GarmentEn string `json:"garment_en"`
	Qty       int    `json:"qty"`
	StageID   int64  `json:"stage_id"`
	DueOn     string `json:"due_on"`
	TrialOn   string `json:"trial_on"`
	Workers   string `json:"workers"`
	OpenWork  int    `json:"open_work"`
}

// Board lists every item of every open order.
func (s *Store) Board(ctx context.Context, q string) ([]BoardItem, error) {
	args := []any{}
	where := ""
	if q = cleanLine(q, 60); q != "" {
		like := "%" + strings.NewReplacer("%", "", "_", "").Replace(q) + "%"
		p := normPhone(q)
		no, _ := strconv.ParseInt(p, 10, 64)
		pl := "\x00"
		if len(p) >= 3 {
			pl = "%" + p + "%"
		}
		where = " AND (o.order_no=? OR c.name LIKE ? OR c.phone LIKE ? OR EXISTS (SELECT 1 FROM work_assignments a JOIN workers w ON w.id=a.worker_id WHERE a.order_item_id=i.id AND w.name LIKE ?))"
		args = append(args, no, like, pl, like)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id,o.id,o.order_no,c.name,c.phone,i.garment_ur,i.garment_en,i.qty,COALESCE(i.stage_id,0),o.due_on,o.trial_on,
		COALESCE((SELECT group_concat(w.name, ', ') FROM work_assignments a JOIN workers w ON w.id=a.worker_id WHERE a.order_item_id=i.id),''),
		(SELECT COUNT(*) FROM work_assignments a WHERE a.order_item_id=i.id AND a.done_on='')
		FROM order_items i JOIN orders o ON o.id=i.order_id JOIN customers c ON c.id=o.customer_id
		WHERE o.status='open'`+where+` ORDER BY o.due_on, o.order_no, i.id LIMIT 2000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BoardItem{}
	for rows.Next() {
		var b BoardItem
		if err := rows.Scan(&b.ItemID, &b.OrderID, &b.OrderNo, &b.Customer, &b.Phone, &b.GarmentUr, &b.GarmentEn, &b.Qty, &b.StageID, &b.DueOn, &b.TrialOn, &b.Workers, &b.OpenWork); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Dashboard is today's summary.
type Dashboard struct {
	Today          string         `json:"today"`
	DueToday       []Order        `json:"due_today"`
	Late           []Order        `json:"late"`
	TrialToday     []Order        `json:"trial_today"`
	ReadyCount     int            `json:"ready_count"`
	OpenCount      int            `json:"open_count"`
	StageCounts    map[string]int `json:"stage_counts"`
	TodayCollected float64        `json:"today_collected"`
	TodayBooked    int            `json:"today_booked"`
	TodayExpenses  float64        `json:"today_expenses"`
	Outstanding    float64        `json:"outstanding"`
}

// Dashboard builds the home screen numbers.
func (s *Store) Dashboard(ctx context.Context) (*Dashboard, error) {
	d := &Dashboard{Today: s.today(), StageCounts: map[string]int{}}
	var err error
	if d.DueToday, err = s.Orders(ctx, OrderFilter{Status: "due_today", Limit: 50}); err != nil {
		return nil, err
	}
	if d.Late, err = s.Orders(ctx, OrderFilter{Status: "late", Limit: 50}); err != nil {
		return nil, err
	}
	if d.TrialToday, err = s.Orders(ctx, OrderFilter{Status: "trial_today", Limit: 50}); err != nil {
		return nil, err
	}
	ready, err := s.Orders(ctx, OrderFilter{Status: "ready", Limit: 2000})
	if err != nil {
		return nil, err
	}
	d.ReadyCount = len(ready)
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(i.stage_id,0), SUM(i.qty) FROM order_items i JOIN orders o ON o.id=i.order_id WHERE o.status='open' GROUP BY i.stage_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return nil, err
		}
		d.StageCounts[strconv.FormatInt(id, 10)] = n
	}
	rows.Close()
	q := s.DB.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM orders WHERE status='open'),
		COALESCE((SELECT SUM(amount) FROM payments WHERE paid_on=?),0),
		(SELECT COUNT(*) FROM orders WHERE booked_on=? AND status<>'cancelled'),
		COALESCE((SELECT SUM(amount) FROM expenses WHERE spent_on=?),0),
		COALESCE((SELECT SUM(total) FROM orders WHERE status<>'cancelled'),0) - COALESCE((SELECT SUM(p.amount) FROM payments p JOIN orders o ON o.id=p.order_id WHERE o.status<>'cancelled'),0)`,
		d.Today, d.Today, d.Today)
	if err := q.Scan(&d.OpenCount, &d.TodayCollected, &d.TodayBooked, &d.TodayExpenses, &d.Outstanding); err != nil {
		return nil, err
	}
	d.Outstanding = round2(d.Outstanding)
	return d, nil
}
