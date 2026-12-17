package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
)

// ---------- settings ----------

// Setting reads one setting ("" when missing).
func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

// SettingInt reads a number setting with a fallback.
func (s *Store) SettingInt(ctx context.Context, key string, def int) int {
	v, err := s.Setting(ctx, key)
	if err != nil {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

// SetSettingInternal writes a setting without the user-facing checks.
func (s *Store) SetSettingInternal(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// Settings returns every public setting.
func (s *Store) Settings(ctx context.Context) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT key,value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for k, v := range DefaultSettings {
		out[k] = v
	}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		if k == "recovery_hash" {
			continue
		}
		out[k] = v
	}
	return out, rows.Err()
}

var internalKeys = map[string]bool{"setup_done": true, "last_backup": true, "recovery_hash": true}

const maxLogoLen = 700_000

func validateSetting(k, v string) (string, error) {
	switch k {
	case "language", "receipt_lang":
		if v != "ur" && v != "en" {
			return "", uerr("err_setting")
		}
	case "logo":
		if v != "" && !(strings.HasPrefix(v, "data:image/png;base64,") || strings.HasPrefix(v, "data:image/jpeg;base64,")) {
			return "", uerr("err_logo")
		}
		if len(v) > maxLogoLen {
			return "", uerr("err_logo_big")
		}
		return v, nil
	case "decimals":
		if v != "0" && v != "2" {
			return "", uerr("err_setting")
		}
	case "date_format":
		if v != "dd-mm-yyyy" && v != "yyyy-mm-dd" && v != "dd/mm/yyyy" {
			return "", uerr("err_setting")
		}
	case "receipt_show_logo", "receipt_urdu_digits", "nastaliq_titles":
		if v != "0" && v != "1" {
			return "", uerr("err_setting")
		}
	case "receipt_start", "delivery_days", "backup_hours", "backup_keep", "idle_minutes":
		n, err := strconv.Atoi(strings.TrimSpace(v))
		lim := map[string][2]int{"receipt_start": {1, 99999999}, "delivery_days": {0, 365}, "backup_hours": {0, 720}, "backup_keep": {1, 500}, "idle_minutes": {0, 240}}[k]
		if err != nil || n < lim[0] || n > lim[1] {
			return "", uerr("err_setting_number")
		}
		return strconv.Itoa(n), nil
	case "country_code":
		v = strings.TrimPrefix(strings.TrimSpace(v), "+")
		if _, err := strconv.Atoi(v); err != nil || len(v) > 4 {
			return "", uerr("err_setting")
		}
		return v, nil
	case "receipt_footer", "address", "ready_msg_ur", "ready_msg_en":
		return clean(v, 400), nil
	case "backup_dir":
		return cleanLine(v, 400), nil
	}
	return cleanLine(v, 120), nil
}

// SaveSettings validates and writes a set of settings.
func (s *Store) SaveSettings(ctx context.Context, in map[string]string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range in {
		if _, ok := DefaultSettings[k]; !ok || internalKeys[k] {
			continue
		}
		cv, err := validateSetting(k, v)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, cv); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------- catalog: garments, fields, design options, stages, expense categories ----------

// Field is one measurement box of a garment type.
type Field struct {
	ID     int64  `json:"id"`
	NameUr string `json:"name_ur"`
	NameEn string `json:"name_en"`
	Unit   string `json:"unit"`
}

// Option is one design choice (collar, cuff ...) with its extra price.
type Option struct {
	ID      int64   `json:"id"`
	GroupUr string  `json:"group_ur"`
	GroupEn string  `json:"group_en"`
	NameUr  string  `json:"name_ur"`
	NameEn  string  `json:"name_en"`
	Extra   float64 `json:"extra_price"`
}

// Garment is a garment type with its measurement boxes and design options.
type Garment struct {
	ID          int64    `json:"id"`
	NameUr      string   `json:"name_ur"`
	NameEn      string   `json:"name_en"`
	BaseRate    float64  `json:"base_rate"`
	DefaultDays int      `json:"default_days"`
	IsActive    bool     `json:"is_active"`
	Fields      []Field  `json:"fields"`
	Options     []Option `json:"options"`
}

// Stage is one step an order item passes through.
type Stage struct {
	ID       int64  `json:"id"`
	NameUr   string `json:"name_ur"`
	NameEn   string `json:"name_en"`
	IsFinal  bool   `json:"is_final"`
	IsActive bool   `json:"is_active"`
}

// ExpenseCat is a kind of shop expense.
type ExpenseCat struct {
	ID       int64  `json:"id"`
	NameUr   string `json:"name_ur"`
	NameEn   string `json:"name_en"`
	IsActive bool   `json:"is_active"`
}

// Catalog is everything the screens need to build forms.
type Catalog struct {
	Garments    []Garment    `json:"garments"`
	Stages      []Stage      `json:"stages"`
	ExpenseCats []ExpenseCat `json:"expense_categories"`
}

// Catalog loads all garments (active and not), stages and expense categories.
func (s *Store) Catalog(ctx context.Context) (*Catalog, error) {
	c := &Catalog{Garments: []Garment{}, Stages: []Stage{}, ExpenseCats: []ExpenseCat{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT id,name_ur,name_en,base_rate,default_days,is_active FROM garment_types ORDER BY sort_order,id`)
	if err != nil {
		return nil, err
	}
	idx := map[int64]int{}
	for rows.Next() {
		var g Garment
		var a int
		if err := rows.Scan(&g.ID, &g.NameUr, &g.NameEn, &g.BaseRate, &g.DefaultDays, &a); err != nil {
			rows.Close()
			return nil, err
		}
		g.IsActive = a == 1
		g.Fields, g.Options = []Field{}, []Option{}
		idx[g.ID] = len(c.Garments)
		c.Garments = append(c.Garments, g)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT id,garment_type_id,name_ur,name_en,unit FROM measurement_fields WHERE is_active=1 ORDER BY sort_order,id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var f Field
		var gid int64
		if err := rows.Scan(&f.ID, &gid, &f.NameUr, &f.NameEn, &f.Unit); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := idx[gid]; ok {
			c.Garments[i].Fields = append(c.Garments[i].Fields, f)
		}
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT id,garment_type_id,group_ur,group_en,name_ur,name_en,extra_price FROM design_options WHERE is_active=1 ORDER BY sort_order,id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o Option
		var gid int64
		if err := rows.Scan(&o.ID, &gid, &o.GroupUr, &o.GroupEn, &o.NameUr, &o.NameEn, &o.Extra); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := idx[gid]; ok {
			c.Garments[i].Options = append(c.Garments[i].Options, o)
		}
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT id,name_ur,name_en,is_final,is_active FROM order_stages ORDER BY sort_order,id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var st Stage
		var f, a int
		if err := rows.Scan(&st.ID, &st.NameUr, &st.NameEn, &f, &a); err != nil {
			rows.Close()
			return nil, err
		}
		st.IsFinal, st.IsActive = f == 1, a == 1
		c.Stages = append(c.Stages, st)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT id,name_ur,name_en,is_active FROM expense_categories ORDER BY sort_order,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e ExpenseCat
		var a int
		if err := rows.Scan(&e.ID, &e.NameUr, &e.NameEn, &a); err != nil {
			return nil, err
		}
		e.IsActive = a == 1
		c.ExpenseCats = append(c.ExpenseCats, e)
	}
	return c, rows.Err()
}

func names(ur, en string) (string, string, error) {
	ur, en = cleanLine(ur, 60), cleanLine(en, 60)
	if ur == "" && en == "" {
		return "", "", uerr("err_name_required")
	}
	if ur == "" {
		ur = en
	}
	if en == "" {
		en = ur
	}
	return ur, en, nil
}

// SaveGarment adds or edits a garment type together with its measurement
// boxes and design options. The order of Fields and Options is kept.
// Boxes or options left out are removed (old orders keep their own copy).
func (s *Store) SaveGarment(ctx context.Context, g Garment) (int64, error) {
	var err error
	if g.NameUr, g.NameEn, err = names(g.NameUr, g.NameEn); err != nil {
		return 0, err
	}
	if g.BaseRate, err = money(g.BaseRate); err != nil {
		return 0, err
	}
	if g.DefaultDays < 0 || g.DefaultDays > 365 {
		return 0, uerr("err_setting_number")
	}
	if len(g.Fields) > 60 || len(g.Options) > 120 {
		return 0, uerr("err_too_many")
	}
	now := s.stamp()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id := g.ID
	if id == 0 {
		var maxSort int
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order),0) FROM garment_types`).Scan(&maxSort)
		res, err := tx.ExecContext(ctx, `INSERT INTO garment_types(name_ur,name_en,base_rate,default_days,sort_order,is_active,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
			g.NameUr, g.NameEn, g.BaseRate, g.DefaultDays, maxSort+1, b2i(g.IsActive), now, now)
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
	} else {
		res, err := tx.ExecContext(ctx, `UPDATE garment_types SET name_ur=?,name_en=?,base_rate=?,default_days=?,is_active=?,updated_at=? WHERE id=?`,
			g.NameUr, g.NameEn, g.BaseRate, g.DefaultDays, b2i(g.IsActive), now, id)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return 0, ErrNotFound
		}
	}
	keep := []string{}
	for i, f := range g.Fields {
		ur, en, err := names(f.NameUr, f.NameEn)
		if err != nil {
			return 0, err
		}
		unit := cleanLine(f.Unit, 10)
		if unit == "" {
			unit = "in"
		}
		fid := f.ID
		if fid != 0 {
			res, err := tx.ExecContext(ctx, `UPDATE measurement_fields SET name_ur=?,name_en=?,unit=?,sort_order=?,is_active=1,updated_at=? WHERE id=? AND garment_type_id=?`, ur, en, unit, i+1, now, fid, id)
			if err != nil {
				return 0, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				fid = 0
			}
		}
		if fid == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO measurement_fields(garment_type_id,name_ur,name_en,unit,sort_order,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`, id, ur, en, unit, i+1, now, now)
			if err != nil {
				return 0, err
			}
			fid, _ = res.LastInsertId()
		}
		keep = append(keep, strconv.FormatInt(fid, 10))
	}
	// Removed boxes are only hidden, so saved measurements keep their values
	// if the box is added back later with the same id.
	q := `UPDATE measurement_fields SET is_active=0, updated_at=? WHERE garment_type_id=?`
	if len(keep) > 0 {
		q += ` AND id NOT IN (` + strings.Join(keep, ",") + `)`
	}
	if _, err := tx.ExecContext(ctx, q, now, id); err != nil {
		return 0, err
	}
	keep = keep[:0]
	for i, o := range g.Options {
		gur, gen, err := names(o.GroupUr, o.GroupEn)
		if err != nil {
			return 0, err
		}
		ur, en, err := names(o.NameUr, o.NameEn)
		if err != nil {
			return 0, err
		}
		extra, err := money(o.Extra)
		if err != nil {
			return 0, err
		}
		oid := o.ID
		if oid != 0 {
			res, err := tx.ExecContext(ctx, `UPDATE design_options SET group_ur=?,group_en=?,name_ur=?,name_en=?,extra_price=?,sort_order=?,is_active=1,updated_at=? WHERE id=? AND garment_type_id=?`,
				gur, gen, ur, en, extra, i+1, now, oid, id)
			if err != nil {
				return 0, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				oid = 0
			}
		}
		if oid == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO design_options(garment_type_id,group_ur,group_en,name_ur,name_en,extra_price,sort_order,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
				id, gur, gen, ur, en, extra, i+1, now, now)
			if err != nil {
				return 0, err
			}
			oid, _ = res.LastInsertId()
		}
		keep = append(keep, strconv.FormatInt(oid, 10))
	}
	q = `DELETE FROM design_options WHERE garment_type_id=?`
	if len(keep) > 0 {
		q += ` AND id NOT IN (` + strings.Join(keep, ",") + `)`
	}
	if _, err := tx.ExecContext(ctx, q, id); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// ReorderGarments sets the display order of garment types.
func (s *Store) ReorderGarments(ctx context.Context, ids []int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE garment_types SET sort_order=? WHERE id=?`, i+1, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveStages replaces the list of order stages. Stages left out are deleted
// when no item uses them, otherwise hidden.
func (s *Store) SaveStages(ctx context.Context, list []Stage) error {
	if len(list) == 0 || len(list) > 20 {
		return uerr("err_stages")
	}
	finals, actives := 0, 0
	for _, st := range list {
		if st.IsActive {
			actives++
			if st.IsFinal {
				finals++
			}
		}
	}
	if finals == 0 || actives < 2 {
		return uerr("err_stages")
	}
	now := s.stamp()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	keep := []string{}
	for i, st := range list {
		ur, en, err := names(st.NameUr, st.NameEn)
		if err != nil {
			return err
		}
		id := st.ID
		if id != 0 {
			res, err := tx.ExecContext(ctx, `UPDATE order_stages SET name_ur=?,name_en=?,sort_order=?,is_final=?,is_active=?,updated_at=? WHERE id=?`, ur, en, i+1, b2i(st.IsFinal), b2i(st.IsActive), now, id)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				id = 0
			}
		}
		if id == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO order_stages(name_ur,name_en,sort_order,is_final,is_active,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`, ur, en, i+1, b2i(st.IsFinal), b2i(st.IsActive), now, now)
			if err != nil {
				return err
			}
			id, _ = res.LastInsertId()
		}
		keep = append(keep, strconv.FormatInt(id, 10))
	}
	in := strings.Join(keep, ",")
	if _, err := tx.ExecContext(ctx, `DELETE FROM order_stages WHERE id NOT IN (`+in+`) AND id NOT IN (SELECT stage_id FROM order_items WHERE stage_id IS NOT NULL)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE order_stages SET is_active=0, sort_order=999 WHERE id NOT IN (`+in+`)`); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveExpenseCats replaces the list of expense categories (unused ones
// left out are deleted, used ones hidden).
func (s *Store) SaveExpenseCats(ctx context.Context, list []ExpenseCat) error {
	if len(list) > 60 {
		return uerr("err_too_many")
	}
	now := s.stamp()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	keep := []string{"0"}
	for i, c := range list {
		ur, en, err := names(c.NameUr, c.NameEn)
		if err != nil {
			return err
		}
		id := c.ID
		if id != 0 {
			res, err := tx.ExecContext(ctx, `UPDATE expense_categories SET name_ur=?,name_en=?,sort_order=?,is_active=?,updated_at=? WHERE id=?`, ur, en, i+1, b2i(c.IsActive), now, id)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				id = 0
			}
		}
		if id == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO expense_categories(name_ur,name_en,sort_order,is_active,created_at,updated_at) VALUES(?,?,?,?,?,?)`, ur, en, i+1, b2i(c.IsActive), now, now)
			if err != nil {
				return err
			}
			id, _ = res.LastInsertId()
		}
		keep = append(keep, strconv.FormatInt(id, 10))
	}
	in := strings.Join(keep, ",")
	if _, err := tx.ExecContext(ctx, `DELETE FROM expense_categories WHERE id NOT IN (`+in+`) AND id NOT IN (SELECT category_id FROM expenses)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE expense_categories SET is_active=0, sort_order=999 WHERE id NOT IN (`+in+`)`); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- shop setup export / import ----------

// SetupFile is a shop's whole setup (no customers, orders or licence) so a
// similar shop can be set up in one step.
type SetupFile struct {
	App         string            `json:"app"`
	Kind        string            `json:"kind"`
	Version     int               `json:"version"`
	Settings    map[string]string `json:"settings"`
	Garments    []Garment         `json:"garments"`
	Stages      []Stage           `json:"stages"`
	ExpenseCats []ExpenseCat      `json:"expense_categories"`
}

// ExportSetup returns the setup as JSON.
func (s *Store) ExportSetup(ctx context.Context) ([]byte, error) {
	set, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	for k := range internalKeys {
		delete(set, k)
	}
	delete(set, "backup_dir")
	c, err := s.Catalog(ctx)
	if err != nil {
		return nil, err
	}
	f := SetupFile{App: "CoachproTailor", Kind: "setup", Version: 1, Settings: set, Stages: c.Stages, ExpenseCats: c.ExpenseCats}
	for _, g := range c.Garments {
		f.Garments = append(f.Garments, g)
	}
	return json.MarshalIndent(f, "", " ")
}

// ImportSetup loads a setup file. It is only allowed while the shop has no
// customers or orders yet, so nothing that is already in use is replaced.
func (s *Store) ImportSetup(ctx context.Context, data []byte) error {
	var f SetupFile
	if err := json.Unmarshal(data, &f); err != nil || f.App != "CoachproTailor" || f.Kind != "setup" || f.Version != 1 {
		return uerr("err_setup_file")
	}
	if len(f.Garments) == 0 || len(f.Garments) > 100 {
		return uerr("err_setup_file")
	}
	var used int
	if err := s.DB.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM customers)+(SELECT COUNT(*) FROM orders)+(SELECT COUNT(*) FROM workers)+(SELECT COUNT(*) FROM expenses)`).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return uerr("err_setup_in_use")
	}
	// Check everything before the old catalog is cleared.
	for _, g := range f.Garments {
		if _, _, err := names(g.NameUr, g.NameEn); err != nil {
			return uerr("err_setup_file")
		}
		if _, err := money(g.BaseRate); err != nil || g.DefaultDays < 0 || g.DefaultDays > 365 || len(g.Fields) > 60 || len(g.Options) > 120 {
			return uerr("err_setup_file")
		}
		for _, x := range g.Fields {
			if _, _, err := names(x.NameUr, x.NameEn); err != nil {
				return uerr("err_setup_file")
			}
		}
		for _, o := range g.Options {
			_, _, e1 := names(o.GroupUr, o.GroupEn)
			_, _, e2 := names(o.NameUr, o.NameEn)
			_, e3 := money(o.Extra)
			if e1 != nil || e2 != nil || e3 != nil {
				return uerr("err_setup_file")
			}
		}
	}
	finals := 0
	for _, st := range f.Stages {
		if _, _, err := names(st.NameUr, st.NameEn); err != nil {
			return uerr("err_setup_file")
		}
		if st.IsFinal && st.IsActive {
			finals++
		}
	}
	if finals == 0 || len(f.Stages) < 2 || len(f.Stages) > 20 || len(f.ExpenseCats) > 60 {
		return uerr("err_setup_file")
	}
	for _, c := range f.ExpenseCats {
		if _, _, err := names(c.NameUr, c.NameEn); err != nil {
			return uerr("err_setup_file")
		}
	}
	for k, v := range f.Settings {
		if _, ok := DefaultSettings[k]; ok && !internalKeys[k] {
			if _, err := validateSetting(k, v); err != nil {
				return uerr("err_setup_file")
			}
		}
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM worker_rates; DELETE FROM design_options; DELETE FROM measurement_fields; DELETE FROM garment_types; DELETE FROM order_stages; DELETE FROM expense_categories;`); err != nil {
		return err
	}
	for _, g := range f.Garments {
		g.ID = 0
		for i := range g.Fields {
			g.Fields[i].ID = 0
		}
		for i := range g.Options {
			g.Options[i].ID = 0
		}
		if _, err := s.SaveGarment(ctx, g); err != nil {
			return err
		}
	}
	for i := range f.Stages {
		f.Stages[i].ID = 0
	}
	if err := s.SaveStages(ctx, f.Stages); err != nil {
		return err
	}
	for i := range f.ExpenseCats {
		f.ExpenseCats[i].ID = 0
	}
	if err := s.SaveExpenseCats(ctx, f.ExpenseCats); err != nil {
		return err
	}
	return s.SaveSettings(ctx, f.Settings)
}
