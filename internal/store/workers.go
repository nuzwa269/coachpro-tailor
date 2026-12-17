package store

import (
	"context"
	"database/sql"
	"errors"
)

// Worker is a karigar (craftsman) paid per piece.
type Worker struct {
	ID       int64             `json:"id"`
	Name     string            `json:"name"`
	Phone    string            `json:"phone"`
	Skill    string            `json:"skill"`
	IsActive bool              `json:"is_active"`
	Rates    map[int64]float64 `json:"rates"` // garment type id -> piece rate
	Earned   float64           `json:"earned"`
	Paid     float64           `json:"paid"`
	Balance  float64           `json:"balance"`
	OpenWork int               `json:"open_work"`
}

// Workers lists workers with their running balance.
func (s *Store) Workers(ctx context.Context) ([]Worker, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT w.id,w.name,w.phone,w.skill,w.is_active,
		COALESCE((SELECT SUM(amount) FROM work_assignments a WHERE a.worker_id=w.id AND a.done_on<>''),0),
		COALESCE((SELECT SUM(amount) FROM worker_payments p WHERE p.worker_id=w.id),0),
		(SELECT COUNT(*) FROM work_assignments a WHERE a.worker_id=w.id AND a.done_on='')
		FROM workers w ORDER BY w.is_active DESC, w.name`)
	if err != nil {
		return nil, err
	}
	out := []Worker{}
	idx := map[int64]int{}
	for rows.Next() {
		var w Worker
		var a int
		if err := rows.Scan(&w.ID, &w.Name, &w.Phone, &w.Skill, &a, &w.Earned, &w.Paid, &w.OpenWork); err != nil {
			rows.Close()
			return nil, err
		}
		w.IsActive = a == 1
		w.Earned, w.Paid = round2(w.Earned), round2(w.Paid)
		w.Balance = round2(w.Earned - w.Paid)
		w.Rates = map[int64]float64{}
		idx[w.ID] = len(out)
		out = append(out, w)
	}
	rows.Close()
	rr, err := s.DB.QueryContext(ctx, `SELECT worker_id,garment_type_id,rate FROM worker_rates`)
	if err != nil {
		return nil, err
	}
	defer rr.Close()
	for rr.Next() {
		var wid, gid int64
		var rate float64
		if err := rr.Scan(&wid, &gid, &rate); err != nil {
			return nil, err
		}
		if i, ok := idx[wid]; ok {
			out[i].Rates[gid] = rate
		}
	}
	return out, rr.Err()
}

// SaveWorker adds or edits a worker and their piece rates.
func (s *Store) SaveWorker(ctx context.Context, w Worker) (int64, error) {
	w.Name = cleanLine(w.Name, 60)
	if w.Name == "" {
		return 0, uerr("err_name_required")
	}
	now := s.stamp()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id := w.ID
	if id == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO workers(name,phone,skill,is_active,created_at,updated_at) VALUES(?,?,?,?,?,?)`, w.Name, normPhone(w.Phone), cleanLine(w.Skill, 60), b2i(w.IsActive), now, now)
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
	} else {
		res, err := tx.ExecContext(ctx, `UPDATE workers SET name=?,phone=?,skill=?,is_active=?,updated_at=? WHERE id=?`, w.Name, normPhone(w.Phone), cleanLine(w.Skill, 60), b2i(w.IsActive), now, id)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return 0, ErrNotFound
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM worker_rates WHERE worker_id=?`, id); err != nil {
		return 0, err
	}
	for gid, rate := range w.Rates {
		r, err := money(rate)
		if err != nil {
			return 0, err
		}
		if r == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO worker_rates(worker_id,garment_type_id,rate,created_at,updated_at) SELECT ?,id,?,?,? FROM garment_types WHERE id=?`, id, r, now, now, gid); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// AssignWork gives an item to a worker. The piece rate comes from the
// worker's rate for that garment unless a rate is given.
func (s *Store) AssignWork(ctx context.Context, itemID, workerID int64, task string, rate *float64) (int64, error) {
	var gid int64
	var qty int
	var status string
	err := s.DB.QueryRowContext(ctx, `SELECT i.garment_type_id,i.qty,o.status FROM order_items i JOIN orders o ON o.id=i.order_id WHERE i.id=?`, itemID).Scan(&gid, &qty, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if status != "open" {
		return 0, uerr("err_order_closed")
	}
	var active int
	if err := s.DB.QueryRowContext(ctx, `SELECT is_active FROM workers WHERE id=?`, workerID).Scan(&active); err != nil || active == 0 {
		return 0, uerr("err_worker")
	}
	r := 0.0
	if rate != nil {
		if r, err = money(*rate); err != nil {
			return 0, err
		}
	} else {
		_ = s.DB.QueryRowContext(ctx, `SELECT rate FROM worker_rates WHERE worker_id=? AND garment_type_id=?`, workerID, gid).Scan(&r)
	}
	now := s.stamp()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO work_assignments(order_item_id,worker_id,task,qty,rate,amount,assigned_on,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		itemID, workerID, cleanLine(task, 60), qty, r, round2(r*float64(qty)), s.today(), now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SetWorkDone marks work finished (its amount goes to the worker's account)
// or not finished.
func (s *Store) SetWorkDone(ctx context.Context, id int64, done bool, on string) error {
	if on == "" {
		on = s.today()
	}
	if !validDate(on) {
		return uerr("err_date")
	}
	if !done {
		on = ""
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE work_assignments SET done_on=?, updated_at=? WHERE id=?`, on, s.stamp(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAssignment removes work that was not finished.
func (s *Store) DeleteAssignment(ctx context.Context, id int64) error {
	var done string
	if err := s.DB.QueryRowContext(ctx, `SELECT done_on FROM work_assignments WHERE id=?`, id).Scan(&done); err != nil {
		return ErrNotFound
	}
	if done != "" {
		return uerr("err_work_done")
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM work_assignments WHERE id=?`, id)
	return err
}

// WorkerPayment is money given to a worker (wages or advance).
type WorkerPayment struct {
	ID       int64   `json:"id"`
	WorkerID int64   `json:"worker_id"`
	Amount   float64 `json:"amount"`
	Kind     string  `json:"kind"`
	PaidOn   string  `json:"paid_on"`
	Note     string  `json:"note"`
	Worker   string  `json:"worker,omitempty"`
}

// AddWorkerPayment records wages or an advance.
func (s *Store) AddWorkerPayment(ctx context.Context, userID int64, p WorkerPayment) (int64, error) {
	var err error
	if p.Amount, err = money(p.Amount); err != nil || p.Amount == 0 {
		return 0, uerr("err_amount")
	}
	if p.Kind != "advance" {
		p.Kind = "payment"
	}
	if p.PaidOn == "" {
		p.PaidOn = s.today()
	}
	if !validDate(p.PaidOn) {
		return 0, uerr("err_date")
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM workers WHERE id=?`, p.WorkerID).Scan(&n); err != nil || n == 0 {
		return 0, uerr("err_worker")
	}
	now := s.stamp()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO worker_payments(worker_id,amount,kind,paid_on,note,user_id,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
		p.WorkerID, p.Amount, p.Kind, p.PaidOn, cleanLine(p.Note, 120), userID, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteWorkerPayment removes a wrong entry.
func (s *Store) DeleteWorkerPayment(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM worker_payments WHERE id=?`, id)
	return err
}

// Ledger is a worker's account for a period (also the worker slip).
type Ledger struct {
	Worker       Worker          `json:"worker"`
	From         string          `json:"from"`
	To           string          `json:"to"`
	Opening      float64         `json:"opening"`
	Done         []Assignment    `json:"done"`
	Pending      []Assignment    `json:"pending"`
	Payments     []WorkerPayment `json:"payments"`
	EarnedPeriod float64         `json:"earned_period"`
	PaidPeriod   float64         `json:"paid_period"`
	AdvPeriod    float64         `json:"advance_period"`
	Closing      float64         `json:"closing"`
}

// WorkerLedger returns finished work, payments and balances for a period.
func (s *Store) WorkerLedger(ctx context.Context, workerID int64, from, to string) (*Ledger, error) {
	if !validDate(from) || !validDate(to) {
		return nil, uerr("err_date")
	}
	if to == "" {
		to = s.today()
	}
	ws, err := s.Workers(ctx)
	if err != nil {
		return nil, err
	}
	l := &Ledger{From: from, To: to, Done: []Assignment{}, Pending: []Assignment{}, Payments: []WorkerPayment{}}
	found := false
	for _, w := range ws {
		if w.ID == workerID {
			l.Worker, found = w, true
		}
	}
	if !found {
		return nil, ErrNotFound
	}
	if from != "" {
		var e, p float64
		_ = s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM work_assignments WHERE worker_id=? AND done_on<>'' AND done_on<?`, workerID, from).Scan(&e)
		_ = s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM worker_payments WHERE worker_id=? AND paid_on<?`, workerID, from).Scan(&p)
		l.Opening = round2(e - p)
	}
	q := `SELECT a.id,a.order_item_id,a.worker_id,'',a.task,a.qty,a.rate,a.amount,a.assigned_on,a.done_on,o.order_no,i.garment_ur,i.garment_en
		FROM work_assignments a JOIN order_items i ON i.id=a.order_item_id JOIN orders o ON o.id=i.order_id WHERE a.worker_id=? `
	load := func(where string, args ...any) ([]Assignment, error) {
		rows, err := s.DB.QueryContext(ctx, q+where, append([]any{workerID}, args...)...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []Assignment{}
		for rows.Next() {
			var a Assignment
			if err := rows.Scan(&a.ID, &a.OrderItemID, &a.WorkerID, &a.WorkerName, &a.Task, &a.Qty, &a.Rate, &a.Amount, &a.AssignedOn, &a.DoneOn, &a.OrderNo, &a.GarmentUr, &a.GarmentEn); err != nil {
				return nil, err
			}
			a.WorkerName = l.Worker.Name
			out = append(out, a)
		}
		return out, rows.Err()
	}
	if l.Done, err = load(`AND a.done_on<>'' AND a.done_on>=? AND a.done_on<=? ORDER BY a.done_on, a.id`, from, to); err != nil {
		return nil, err
	}
	if l.Pending, err = load(`AND a.done_on='' ORDER BY a.assigned_on, a.id`); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id,worker_id,amount,kind,paid_on,note FROM worker_payments WHERE worker_id=? AND paid_on>=? AND paid_on<=? ORDER BY paid_on,id`, workerID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p WorkerPayment
		if err := rows.Scan(&p.ID, &p.WorkerID, &p.Amount, &p.Kind, &p.PaidOn, &p.Note); err != nil {
			return nil, err
		}
		l.Payments = append(l.Payments, p)
		if p.Kind == "advance" {
			l.AdvPeriod += p.Amount
		} else {
			l.PaidPeriod += p.Amount
		}
	}
	for _, a := range l.Done {
		l.EarnedPeriod += a.Amount
	}
	l.EarnedPeriod, l.PaidPeriod, l.AdvPeriod = round2(l.EarnedPeriod), round2(l.PaidPeriod), round2(l.AdvPeriod)
	l.Closing = round2(l.Opening + l.EarnedPeriod - l.PaidPeriod - l.AdvPeriod)
	return l, rows.Err()
}

// ---------- expenses ----------

// Expense is a shop expense.
type Expense struct {
	ID         int64   `json:"id"`
	CategoryID int64   `json:"category_id"`
	Amount     float64 `json:"amount"`
	SpentOn    string  `json:"spent_on"`
	Notes      string  `json:"notes"`
	CatUr      string  `json:"cat_ur"`
	CatEn      string  `json:"cat_en"`
}

// Expenses lists expenses in a date range.
func (s *Store) Expenses(ctx context.Context, from, to string) ([]Expense, error) {
	if from == "" {
		from = "0000-00-00"
	}
	if to == "" {
		to = "9999-99-99"
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT e.id,e.category_id,e.amount,e.spent_on,e.notes,c.name_ur,c.name_en FROM expenses e JOIN expense_categories c ON c.id=e.category_id
		WHERE e.spent_on>=? AND e.spent_on<=? ORDER BY e.spent_on DESC, e.id DESC LIMIT 3000`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Expense{}
	for rows.Next() {
		var e Expense
		if err := rows.Scan(&e.ID, &e.CategoryID, &e.Amount, &e.SpentOn, &e.Notes, &e.CatUr, &e.CatEn); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SaveExpense adds or edits an expense.
func (s *Store) SaveExpense(ctx context.Context, userID int64, e Expense) (int64, error) {
	var err error
	if e.Amount, err = money(e.Amount); err != nil || e.Amount == 0 {
		return 0, uerr("err_amount")
	}
	if e.SpentOn == "" {
		e.SpentOn = s.today()
	}
	if !validDate(e.SpentOn) {
		return 0, uerr("err_date")
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM expense_categories WHERE id=?`, e.CategoryID).Scan(&n); err != nil || n == 0 {
		return 0, uerr("err_category")
	}
	now := s.stamp()
	if e.ID == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO expenses(category_id,amount,spent_on,notes,user_id,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`, e.CategoryID, e.Amount, e.SpentOn, clean(e.Notes, 300), userID, now, now)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE expenses SET category_id=?,amount=?,spent_on=?,notes=?,updated_at=? WHERE id=?`, e.CategoryID, e.Amount, e.SpentOn, clean(e.Notes, 300), now, e.ID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrNotFound
	}
	return e.ID, nil
}

// DeleteExpense removes an expense.
func (s *Store) DeleteExpense(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM expenses WHERE id=?`, id)
	return err
}
