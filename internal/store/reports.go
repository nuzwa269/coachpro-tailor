package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Report is the accounts summary for a period.
type Report struct {
	From           string             `json:"from"`
	To             string             `json:"to"`
	Income         float64            `json:"income"`
	IncomeMethod   map[string]float64 `json:"income_by_method"`
	DailyIncome    []DayAmount        `json:"daily_income"`
	Payments       []Payment          `json:"payments"`
	Booked         int                `json:"booked_count"`
	BookedValue    float64            `json:"booked_value"`
	Delivered      int                `json:"delivered_count"`
	Expenses       float64            `json:"expenses"`
	ExpenseByCat   []CatAmount        `json:"expenses_by_category"`
	WorkerPaid     float64            `json:"worker_paid"`
	WorkerEarned   float64            `json:"worker_earned"`
	Workers        []WorkerSummary    `json:"workers"`
	Profit         float64            `json:"profit"`
	Outstanding    []Order            `json:"outstanding"`
	OutstandingSum float64            `json:"outstanding_sum"`
	Garments       []GarmentSummary   `json:"garments"`
}

// DayAmount is money on one day.
type DayAmount struct {
	Day    string  `json:"day"`
	Amount float64 `json:"amount"`
}

// CatAmount is the total of one expense category.
type CatAmount struct {
	NameUr string  `json:"name_ur"`
	NameEn string  `json:"name_en"`
	Amount float64 `json:"amount"`
}

// WorkerSummary is one worker's work in the period.
type WorkerSummary struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Pieces int     `json:"pieces"`
	Earned float64 `json:"earned"`
	Paid   float64 `json:"paid"`
}

// GarmentSummary counts booked garments by type.
type GarmentSummary struct {
	NameUr string  `json:"name_ur"`
	NameEn string  `json:"name_en"`
	Qty    int     `json:"qty"`
	Amount float64 `json:"amount"`
}

// BuildReport makes the accounts report. Income is cash received in the
// period; profit is income minus expenses minus money paid to workers.
func (s *Store) BuildReport(ctx context.Context, from, to string) (*Report, error) {
	if from == "" {
		from = s.today()[:8] + "01"
	}
	if to == "" {
		to = s.today()
	}
	if !validDate(from) || !validDate(to) || to < from {
		return nil, uerr("err_date")
	}
	r := &Report{From: from, To: to, IncomeMethod: map[string]float64{}, DailyIncome: []DayAmount{}, ExpenseByCat: []CatAmount{}, Workers: []WorkerSummary{}, Garments: []GarmentSummary{}}
	var err error
	if r.Payments, err = s.payments(ctx, `WHERE p.paid_on>=? AND p.paid_on<=?`, from, to); err != nil {
		return nil, err
	}
	days := map[string]float64{}
	for _, p := range r.Payments {
		r.Income += p.Amount
		r.IncomeMethod[p.Method] = round2(r.IncomeMethod[p.Method] + p.Amount)
		days[p.PaidOn] += p.Amount
	}
	for d, a := range days {
		r.DailyIncome = append(r.DailyIncome, DayAmount{d, round2(a)})
	}
	sort.Slice(r.DailyIncome, func(i, j int) bool { return r.DailyIncome[i].Day < r.DailyIncome[j].Day })
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(total),0) FROM orders WHERE status<>'cancelled' AND booked_on>=? AND booked_on<=?`, from, to).Scan(&r.Booked, &r.BookedValue); err != nil {
		return nil, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE status='delivered' AND delivered_on>=? AND delivered_on<=?`, from, to).Scan(&r.Delivered); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT c.name_ur,c.name_en,SUM(e.amount) FROM expenses e JOIN expense_categories c ON c.id=e.category_id WHERE e.spent_on>=? AND e.spent_on<=? GROUP BY c.id ORDER BY SUM(e.amount) DESC`, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c CatAmount
		if err := rows.Scan(&c.NameUr, &c.NameEn, &c.Amount); err != nil {
			rows.Close()
			return nil, err
		}
		c.Amount = round2(c.Amount)
		r.Expenses += c.Amount
		r.ExpenseByCat = append(r.ExpenseByCat, c)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT w.id,w.name,
		COALESCE((SELECT SUM(qty) FROM work_assignments a WHERE a.worker_id=w.id AND a.done_on>=? AND a.done_on<=?),0),
		COALESCE((SELECT SUM(amount) FROM work_assignments a WHERE a.worker_id=w.id AND a.done_on>=? AND a.done_on<=?),0),
		COALESCE((SELECT SUM(amount) FROM worker_payments p WHERE p.worker_id=w.id AND p.paid_on>=? AND p.paid_on<=?),0)
		FROM workers w ORDER BY w.name`, from, to, from, to, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var w WorkerSummary
		if err := rows.Scan(&w.ID, &w.Name, &w.Pieces, &w.Earned, &w.Paid); err != nil {
			rows.Close()
			return nil, err
		}
		if w.Pieces == 0 && w.Paid == 0 {
			continue
		}
		w.Earned, w.Paid = round2(w.Earned), round2(w.Paid)
		r.WorkerEarned += w.Earned
		r.WorkerPaid += w.Paid
		r.Workers = append(r.Workers, w)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT i.garment_ur,i.garment_en,SUM(i.qty),SUM(i.amount) FROM order_items i JOIN orders o ON o.id=i.order_id
		WHERE o.status<>'cancelled' AND o.booked_on>=? AND o.booked_on<=? GROUP BY i.garment_type_id ORDER BY SUM(i.qty) DESC`, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var g GarmentSummary
		if err := rows.Scan(&g.NameUr, &g.NameEn, &g.Qty, &g.Amount); err != nil {
			rows.Close()
			return nil, err
		}
		g.Amount = round2(g.Amount)
		r.Garments = append(r.Garments, g)
	}
	rows.Close()
	if r.Outstanding, err = s.Orders(ctx, OrderFilter{Status: "unpaid", Limit: 2000}); err != nil {
		return nil, err
	}
	for _, o := range r.Outstanding {
		r.OutstandingSum += o.Balance
	}
	r.Income, r.Expenses, r.WorkerPaid, r.WorkerEarned = round2(r.Income), round2(r.Expenses), round2(r.WorkerPaid), round2(r.WorkerEarned)
	r.OutstandingSum, r.BookedValue = round2(r.OutstandingSum), round2(r.BookedValue)
	r.Profit = round2(r.Income - r.Expenses - r.WorkerPaid)
	return r, nil
}

// ---------- backup ----------

// BackupTo writes a consistent copy of the whole database to path.
func (s *Store) BackupTo(ctx context.Context, path string) error {
	_ = os.Remove(path)
	if _, err := s.DB.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	return nil
}

// AutoBackup makes a dated backup in dir when the last one is older than
// the configured interval, then deletes the oldest ones beyond the limit.
// It returns the new file's path, or "" when no backup was due.
func (s *Store) AutoBackup(ctx context.Context, dir string, force bool) (string, error) {
	hours := s.SettingInt(ctx, "backup_hours", 24)
	if hours == 0 && !force {
		return "", nil
	}
	last, _ := s.Setting(ctx, "last_backup")
	now := s.Now()
	if !force && last != "" {
		if t, err := parseStamp(last); err == nil && now.Sub(t).Hours() < float64(hours) {
			return "", nil
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "CoachproTailor-"+now.Format("2006-01-02_1504")+".ctbak")
	if err := s.BackupTo(ctx, path); err != nil {
		return "", err
	}
	_ = s.SetSettingInternal(ctx, "last_backup", s.stamp())
	keep := s.SettingInt(ctx, "backup_keep", 30)
	PruneBackups(dir, keep)
	return path, nil
}

// PruneBackups keeps only the newest n automatic backups in dir.
func PruneBackups(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && strings.HasPrefix(n, "CoachproTailor-") && strings.HasSuffix(n, ".ctbak") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for len(names) > keep {
		_ = os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}

// BackupInfo is one backup file in the backup folder.
type BackupInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Time string `json:"time"`
}

// ListBackups lists backups in dir, newest first.
func ListBackups(dir string) []BackupInfo {
	out := []BackupInfo{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".ctbak") {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, BackupInfo{Name: e.Name(), Size: fi.Size(), Time: fi.ModTime().Format("2006-01-02 15:04")})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}
