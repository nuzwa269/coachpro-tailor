// Package api is the single entry point the screens use: every button
// calls App.Call(method, params). It checks login, role and licence before
// handing the work to the store.
package api

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"coachpro/internal/license"
	"coachpro/internal/store"
)

// Version of the app.
const Version = "1.0.0"

// Native is what the desktop window provides (file dialogs, browser).
type Native interface {
	// SaveFile asks where to save and calls write with the chosen path.
	SaveFile(title, defaultName, filterName, ext string, write func(path string) error) (saved bool, err error)
	// OpenFile asks for a file and returns its path ("" when cancelled).
	OpenFile(title, filterName, ext string) (string, error)
	// PickFolder asks for a folder ("" when cancelled).
	PickFolder(title string) (string, error)
	// OpenURL opens a web address in the default browser.
	OpenURL(u string) error
}

// Marker keeps a copy of the trial start outside the database (registry on
// Windows) so deleting the database does not restart the trial.
type Marker interface {
	Get() string
	Set(v string)
}

// App holds the open shop.
type App struct {
	mu        sync.Mutex
	st        *store.Store
	DBPath    string
	DataDir   string
	Pub       ed25519.PublicKey
	Machine   string
	Policy    license.Policy
	Native    Native
	Marker    Marker
	Now       func() time.Time
	user      *store.User
	lastCall  time.Time
	failed    int
	lockUntil time.Time
	lic       license.State
}

// Open opens the database and works out the licence.
func Open(dbPath string, pub ed25519.PublicKey, machine string, n Native, m Marker) (*App, error) {
	st, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	a := &App{st: st, DBPath: dbPath, DataDir: filepath.Dir(dbPath), Pub: pub, Machine: machine, Policy: license.DefaultPolicy, Native: n, Marker: m, Now: time.Now}
	st.Now = func() time.Time { return a.Now() }
	a.refreshLicence(context.Background(), true)
	return a, nil
}

// Close closes the database.
func (a *App) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.st.Close()
}

// Store gives tests direct access.
func (a *App) Store() *store.Store { return a.st }

// BackupDir is the configured backup folder or the default one.
func (a *App) BackupDir(ctx context.Context) string {
	d, _ := a.st.Setting(ctx, "backup_dir")
	if d == "" {
		d = filepath.Join(a.DataDir, "backups")
	}
	return d
}

// StartupBackup runs the automatic backup if one is due.
func (a *App) StartupBackup() {
	a.mu.Lock()
	defer a.mu.Unlock()
	ctx := context.Background()
	if has, _ := a.st.HasUsers(ctx); !has {
		return
	}
	if _, err := a.st.AutoBackup(ctx, a.BackupDir(ctx), false); err != nil {
		log.Println("auto backup:", err)
	}
}

// refreshLicence reloads the licence state; when touch is true it also
// records today as seen (for the clock check) and syncs the trial marker.
func (a *App) refreshLicence(ctx context.Context, touch bool) {
	row, err := a.st.GetLicense(ctx)
	if err != nil {
		a.lic = license.State{Mode: license.ModeLocked, MachineCode: a.Machine}
		return
	}
	if a.Marker != nil {
		m := a.Marker.Get()
		if m != "" && (row.TrialStartedOn == "" || m < row.TrialStartedOn) {
			row.TrialStartedOn = m
		}
		if row.TrialStartedOn != "" && m == "" {
			a.Marker.Set(row.TrialStartedOn)
		}
	}
	a.lic = license.Evaluate(a.Policy, a.Pub, a.Machine, license.Stored{Key: row.Key, TrialStartedOn: row.TrialStartedOn, LastSeenOn: row.LastSeenOn}, a.Now())
	if touch && a.lic.Mode != license.ModeClock {
		today := a.Now().Format("2006-01-02")
		if row.LastSeenOn < today {
			row.LastSeenOn = today
		}
		row.MachineCode = a.Machine
		_ = a.st.SaveLicense(ctx, row)
	}
}

// Response is what every call returns to the screen.
type Response struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

type handler struct {
	role  string // "" anyone (even logged out), "any" logged in, "owner"
	write bool   // changes data (refused in read-only licence modes)
	setup bool   // also allowed, without login, before the first owner exists
	fn    func(a *App, ctx context.Context, p json.RawMessage) (any, error)
}

var handlers = map[string]handler{}

func reg(name, role string, write bool, fn func(a *App, ctx context.Context, p json.RawMessage) (any, error)) {
	handlers[name] = handler{role: role, write: write, fn: fn}
}

func regSetup(name string, write bool, fn func(a *App, ctx context.Context, p json.RawMessage) (any, error)) {
	handlers[name] = handler{role: "owner", write: write, setup: true, fn: fn}
}

// methods still allowed when the licence has locked the app.
var lockedAllowed = map[string]bool{"app.info": true, "license.state": true, "license.activate": true, "auth.logout": true}

// methods that change data but stay allowed in read-only mode.
var readOnlyAllowed = map[string]bool{"license.activate": true, "auth.changePassword": true, "backup.now": true,
	"backup.saveAs": true, "backup.restore": true, "backup.restoreFile": true, "backup.setDir": true, "setup.startTrial": true}

// Call runs one method. It never panics into the window.
func (a *App) Call(method string, params json.RawMessage) (resp Response) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic in %s: %v", method, r)
			resp = Response{Error: "err_internal"}
		}
	}()
	a.mu.Lock()
	defer a.mu.Unlock()
	ctx := context.Background()
	h, ok := handlers[method]
	if !ok {
		return Response{Error: "err_unknown_method"}
	}
	// session idle timeout (the screen also locks itself)
	now := a.Now()
	if a.user != nil {
		idle := a.st.SettingInt(ctx, "idle_minutes", 15)
		if idle > 0 && now.Sub(a.lastCall) > time.Duration(idle)*time.Minute+30*time.Second {
			a.user = nil
		}
	}
	if a.user != nil {
		a.lastCall = now
	}
	a.refreshLicence(ctx, false)
	if a.lic.Mode == license.ModeLocked && !lockedAllowed[method] {
		return Response{Error: "err_locked"}
	}
	hasUsers, err := a.st.HasUsers(ctx)
	if err != nil {
		return Response{Error: "err_internal"}
	}
	inSetup := !hasUsers && h.setup
	if !inSetup {
		switch h.role {
		case "any":
			if a.user == nil {
				return Response{Error: "err_session"}
			}
		case "owner":
			if a.user == nil {
				return Response{Error: "err_session"}
			}
			if a.user.Role != "owner" {
				return Response{Error: "err_permission"}
			}
		}
	}
	if h.write && !a.lic.CanWrite && !readOnlyAllowed[method] && !(inSetup && a.lic.Mode == license.ModeNone) {
		if a.lic.Mode == license.ModeClock {
			return Response{Error: "err_clock"}
		}
		return Response{Error: "err_readonly"}
	}
	data, err := h.fn(a, ctx, params)
	if err != nil {
		var ue *store.UserError
		switch {
		case errors.As(err, &ue):
			return Response{Error: ue.Code}
		case errors.Is(err, store.ErrNotFound):
			return Response{Error: "err_not_found"}
		default:
			log.Printf("%s: %v", method, err)
			return Response{Error: "err_internal"}
		}
	}
	return Response{OK: true, Data: data}
}

// CallJSON is the string form used by the window binding and the dev server.
func (a *App) CallJSON(method, params string) string {
	if params == "" {
		params = "null"
	}
	r := a.Call(method, json.RawMessage(params))
	b, err := json.Marshal(r)
	if err != nil {
		return `{"ok":false,"error":"err_internal"}`
	}
	return string(b)
}

func decode[T any](p json.RawMessage) (T, error) {
	var v T
	if len(p) == 0 || string(p) == "null" {
		return v, nil
	}
	if err := json.Unmarshal(p, &v); err != nil {
		return v, &store.UserError{Code: "err_bad_request"}
	}
	return v, nil
}

type idParam struct {
	ID int64 `json:"id"`
}

func (a *App) uid() int64 {
	if a.user == nil {
		return 0
	}
	return a.user.ID
}

func (a *App) audit(ctx context.Context, action, table string, id int64, details string) {
	a.st.Audit(ctx, a.uid(), action, table, id, details)
}

func uerr(code string) error { return &store.UserError{Code: code} }

func init() {
	// ----- app & licence -----
	reg("app.info", "", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		a.refreshLicence(ctx, true)
		has, err := a.st.HasUsers(ctx)
		if err != nil {
			return nil, err
		}
		set, err := a.st.Settings(ctx)
		if err != nil {
			return nil, err
		}
		public := map[string]string{}
		for _, k := range []string{"language", "shop_name_ur", "shop_name_en", "logo", "idle_minutes", "nastaliq_titles", "setup_done"} {
			public[k] = set[k]
		}
		return map[string]any{"version": Version, "has_users": has, "user": a.user, "license": a.lic, "settings": public, "today": a.Now().Format("2006-01-02")}, nil
	})
	reg("license.state", "", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		return a.lic, nil
	})
	reg("license.activate", "", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			Key string `json:"key"`
		}](p)
		if err != nil {
			return nil, err
		}
		l, err := license.Verify(a.Pub, in.Key, a.Machine)
		if err != nil {
			return nil, uerr("err_" + err.Error())
		}
		if l.Type != license.TypeLifetime && l.Expires < a.Now().Format("2006-01-02") {
			return nil, uerr("err_licence_expired_key")
		}
		row, err := a.st.GetLicense(ctx)
		if err != nil {
			return nil, err
		}
		row.Key, row.Type, row.ShopName, row.IssuedOn, row.ExpiresOn = strings.TrimSpace(in.Key), l.Type, l.ShopName, l.Issued, l.Expires
		row.MachineCode = a.Machine
		if err := a.st.SaveLicense(ctx, row); err != nil {
			return nil, err
		}
		a.refreshLicence(ctx, true)
		a.audit(ctx, "license.activate", "license", 1, l.Type+" "+l.Expires)
		return a.lic, nil
	})
	regSetup("setup.startTrial", true, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		row, err := a.st.GetLicense(ctx)
		if err != nil {
			return nil, err
		}
		if row.TrialStartedOn == "" {
			row.TrialStartedOn = a.Now().Format("2006-01-02")
			if a.Marker != nil {
				if m := a.Marker.Get(); m != "" && m < row.TrialStartedOn {
					row.TrialStartedOn = m
				} else {
					a.Marker.Set(row.TrialStartedOn)
				}
			}
			if err := a.st.SaveLicense(ctx, row); err != nil {
				return nil, err
			}
		}
		a.refreshLicence(ctx, true)
		return a.lic, nil
	})

	// ----- auth -----
	reg("auth.login", "", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct{ Name, Password string }](p)
		if err != nil {
			return nil, err
		}
		if a.Now().Before(a.lockUntil) {
			return nil, uerr("err_wait")
		}
		u, err := a.st.Login(ctx, in.Name, in.Password)
		if err != nil {
			a.failed++
			if a.failed >= 5 {
				a.lockUntil = a.Now().Add(30 * time.Second)
				a.failed = 0
			}
			return nil, err
		}
		a.failed = 0
		a.user, a.lastCall = u, a.Now()
		a.audit(ctx, "login", "users", u.ID, "")
		return u, nil
	})
	reg("auth.logout", "", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		a.user = nil
		return true, nil
	})
	reg("auth.recover", "", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct{ Name, Key, Password string }](p)
		if err != nil {
			return nil, err
		}
		if a.Now().Before(a.lockUntil) {
			return nil, uerr("err_wait")
		}
		if err := a.st.Recover(ctx, in.Name, in.Key, in.Password); err != nil {
			a.failed++
			if a.failed >= 5 {
				a.lockUntil = a.Now().Add(30 * time.Second)
				a.failed = 0
			}
			return nil, err
		}
		a.audit(ctx, "password.recover", "users", 0, in.Name)
		return true, nil
	})
	reg("auth.changePassword", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			Old string `json:"old"`
			New string `json:"new"`
		}](p)
		if err != nil {
			return nil, err
		}
		return true, a.st.ChangeOwnPassword(ctx, a.uid(), in.Old, in.New)
	})
	regSetup("setup.createOwner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct{ Name, Password string }](p)
		if err != nil {
			return nil, err
		}
		if a.lic.Mode == license.ModeNone {
			return nil, uerr("err_licence_first")
		}
		u, rk, err := a.st.CreateFirstOwner(ctx, in.Name, in.Password)
		if err != nil {
			return nil, err
		}
		a.user, a.lastCall = u, a.Now()
		_ = a.st.SetSettingInternal(ctx, "setup_done", "1")
		a.audit(ctx, "setup.done", "users", u.ID, "")
		return map[string]any{"user": u, "recovery_key": rk}, nil
	})

	// ----- settings & catalog -----
	reg("settings.get", "any", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		s, err := a.st.Settings(ctx)
		if err == nil {
			s["backup_dir_effective"] = a.BackupDir(ctx)
			s["data_path"] = a.DBPath
		}
		return s, err
	})
	regSetup("settings.save", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[map[string]string](p)
		if err != nil {
			return nil, err
		}
		if err := a.st.SaveSettings(ctx, in); err != nil {
			return nil, err
		}
		keys := []string{}
		for k := range in {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		a.audit(ctx, "settings.save", "settings", 0, strings.Join(keys, ","))
		return true, nil
	})
	handlers["settings.get"] = handler{role: "any", setup: true, fn: handlers["settings.get"].fn}
	regSetup("catalog.get", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		return a.st.Catalog(ctx)
	})
	handlers["catalog.get"] = handler{role: "any", setup: true, fn: handlers["catalog.get"].fn}
	regSetup("catalog.saveGarment", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		g, err := decode[store.Garment](p)
		if err != nil {
			return nil, err
		}
		id, err := a.st.SaveGarment(ctx, g)
		if err == nil {
			a.audit(ctx, "garment.save", "garment_types", id, g.NameEn)
		}
		return id, err
	})
	regSetup("catalog.reorderGarments", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		ids, err := decode[[]int64](p)
		if err != nil {
			return nil, err
		}
		return true, a.st.ReorderGarments(ctx, ids)
	})
	regSetup("catalog.saveStages", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		l, err := decode[[]store.Stage](p)
		if err != nil {
			return nil, err
		}
		return true, a.st.SaveStages(ctx, l)
	})
	regSetup("catalog.saveExpenseCats", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		l, err := decode[[]store.ExpenseCat](p)
		if err != nil {
			return nil, err
		}
		return true, a.st.SaveExpenseCats(ctx, l)
	})
	reg("setup.export", "owner", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		data, err := a.st.ExportSetup(ctx)
		if err != nil {
			return nil, err
		}
		return a.saveBytes("Save shop setup", "shop-setup.ctsetup", "Coachpro setup", "ctsetup", data)
	})
	regSetup("setup.import", true, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		if a.Native == nil {
			return nil, uerr("err_no_dialog")
		}
		path, err := a.Native.OpenFile("Open shop setup", "Coachpro setup", "ctsetup")
		if err != nil || path == "" {
			return false, err
		}
		data, err := readLimited(path, 5<<20)
		if err != nil {
			return nil, uerr("err_setup_file")
		}
		if err := a.st.ImportSetup(ctx, data); err != nil {
			return nil, err
		}
		a.audit(ctx, "setup.import", "settings", 0, filepath.Base(path))
		return true, nil
	})

	// ----- customers & measurements -----
	reg("customers.list", "any", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			Q     string `json:"q"`
			Limit int    `json:"limit"`
		}](p)
		if err != nil {
			return nil, err
		}
		return a.st.Customers(ctx, in.Q, in.Limit)
	})
	reg("customers.byPhone", "any", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct{ Phone string }](p)
		if err != nil {
			return nil, err
		}
		return a.st.FindCustomersByPhone(ctx, in.Phone)
	})
	reg("customers.get", "any", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		c, err := a.st.GetCustomer(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		ms, err := a.st.Measurements(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		os, err := a.st.Orders(ctx, store.OrderFilter{CustomerID: in.ID, Limit: 500})
		if err != nil {
			return nil, err
		}
		return map[string]any{"customer": c, "measurements": ms, "orders": os}, nil
	})
	reg("customers.save", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		c, err := decode[store.Customer](p)
		if err != nil {
			return nil, err
		}
		return a.st.SaveCustomer(ctx, c)
	})
	reg("customers.delete", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		if err := a.st.DeleteCustomer(ctx, in.ID); err != nil {
			return nil, err
		}
		a.audit(ctx, "customer.delete", "customers", in.ID, "")
		return true, nil
	})
	reg("measurements.save", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		m, err := decode[store.Measurement](p)
		if err != nil {
			return nil, err
		}
		return a.st.SaveMeasurement(ctx, m)
	})
	reg("measurements.delete", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		return true, a.st.DeleteMeasurement(ctx, in.ID)
	})

	// ----- orders -----
	reg("orders.create", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[store.OrderInput](p)
		if err != nil {
			return nil, err
		}
		id, no, err := a.st.CreateOrder(ctx, a.uid(), in)
		if err != nil {
			return nil, err
		}
		a.audit(ctx, "order.create", "orders", id, "#"+strconv.FormatInt(no, 10))
		return map[string]int64{"id": id, "order_no": no}, nil
	})
	reg("orders.update", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[store.OrderInput](p)
		if err != nil {
			return nil, err
		}
		if err := a.st.UpdateOrder(ctx, in); err != nil {
			return nil, err
		}
		a.audit(ctx, "order.update", "orders", in.ID, "")
		return true, nil
	})
	reg("orders.get", "any", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		return a.st.GetOrder(ctx, in.ID)
	})
	reg("orders.byNo", "any", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			No int64 `json:"no"`
		}](p)
		if err != nil {
			return nil, err
		}
		return a.st.OrderIDByNo(ctx, in.No)
	})
	reg("orders.list", "any", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		f, err := decode[store.OrderFilter](p)
		if err != nil {
			return nil, err
		}
		return a.st.Orders(ctx, f)
	})
	reg("orders.photo", "any", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		return a.st.Photo(ctx, in.ID)
	})
	reg("orders.setStage", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			ItemID  int64 `json:"item_id"`
			StageID int64 `json:"stage_id"`
		}](p)
		if err != nil {
			return nil, err
		}
		return true, a.st.SetItemStage(ctx, in.ItemID, in.StageID)
	})
	reg("orders.deliver", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			ID    int64  `json:"id"`
			On    string `json:"on"`
			Force bool   `json:"force"`
		}](p)
		if err != nil {
			return nil, err
		}
		if err := a.st.Deliver(ctx, in.ID, in.On, in.Force); err != nil {
			return nil, err
		}
		a.audit(ctx, "order.deliver", "orders", in.ID, "")
		return true, nil
	})
	reg("orders.reopen", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		a.audit(ctx, "order.reopen", "orders", in.ID, "")
		return true, a.st.Reopen(ctx, in.ID)
	})
	reg("orders.cancel", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		if err := a.st.Cancel(ctx, in.ID); err != nil {
			return nil, err
		}
		a.audit(ctx, "order.cancel", "orders", in.ID, "")
		return true, nil
	})
	reg("payments.add", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[store.Payment](p)
		if err != nil {
			return nil, err
		}
		id, err := a.st.AddPayment(ctx, a.uid(), in)
		if err == nil {
			a.audit(ctx, "payment.add", "payments", id, fmt.Sprintf("order %d amount %.2f", in.OrderID, in.Amount))
		}
		return id, err
	})
	reg("payments.delete", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		oid, err := a.st.DeletePayment(ctx, in.ID)
		if err == nil {
			a.audit(ctx, "payment.delete", "payments", in.ID, fmt.Sprintf("order %d", oid))
		}
		return true, err
	})
	reg("board.get", "any", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct{ Q string }](p)
		if err != nil {
			return nil, err
		}
		return a.st.Board(ctx, in.Q)
	})
	reg("dashboard.get", "any", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		return a.st.Dashboard(ctx)
	})
	reg("whatsapp.ready", "any", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			ID   int64  `json:"id"`
			Lang string `json:"lang"`
		}](p)
		if err != nil {
			return nil, err
		}
		o, err := a.st.GetOrder(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		set, err := a.st.Settings(ctx)
		if err != nil {
			return nil, err
		}
		phone := waPhone(o.CustPhone, set["country_code"])
		if phone == "" {
			return nil, uerr("err_no_phone")
		}
		lang := in.Lang
		if lang != "en" {
			lang = "ur"
		}
		shop := set["shop_name_"+lang]
		msg := strings.NewReplacer("{name}", o.CustName, "{order}", strconv.FormatInt(o.OrderNo, 10),
			"{balance}", set["currency"]+" "+strconv.FormatFloat(o.Balance, 'f', -1, 64), "{shop}", shop, "{due}", o.DueOn).Replace(set["ready_msg_"+lang])
		u := "https://wa.me/" + phone + "?text=" + url.QueryEscape(msg)
		if a.Native == nil {
			return u, nil
		}
		return u, a.Native.OpenURL(u)
	})

	// ----- workers -----
	reg("workers.list", "any", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		ws, err := a.st.Workers(ctx)
		if err != nil {
			return nil, err
		}
		if a.user.Role != "owner" { // counter staff do not see money owed
			for i := range ws {
				ws[i].Earned, ws[i].Paid, ws[i].Balance, ws[i].Rates = 0, 0, 0, map[int64]float64{}
			}
		}
		return ws, nil
	})
	reg("workers.save", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		w, err := decode[store.Worker](p)
		if err != nil {
			return nil, err
		}
		return a.st.SaveWorker(ctx, w)
	})
	reg("workers.assign", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			ItemID   int64    `json:"item_id"`
			WorkerID int64    `json:"worker_id"`
			Task     string   `json:"task"`
			Rate     *float64 `json:"rate"`
		}](p)
		if err != nil {
			return nil, err
		}
		if a.user != nil && a.user.Role != "owner" {
			in.Rate = nil // only the owner can change a piece rate
		}
		return a.st.AssignWork(ctx, in.ItemID, in.WorkerID, in.Task, in.Rate)
	})
	reg("workers.setDone", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			ID   int64  `json:"id"`
			Done bool   `json:"done"`
			On   string `json:"on"`
		}](p)
		if err != nil {
			return nil, err
		}
		return true, a.st.SetWorkDone(ctx, in.ID, in.Done, in.On)
	})
	reg("workers.unassign", "any", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		return true, a.st.DeleteAssignment(ctx, in.ID)
	})
	reg("workers.pay", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[store.WorkerPayment](p)
		if err != nil {
			return nil, err
		}
		id, err := a.st.AddWorkerPayment(ctx, a.uid(), in)
		if err == nil {
			a.audit(ctx, "worker.pay", "worker_payments", id, fmt.Sprintf("%s %.2f", in.Kind, in.Amount))
		}
		return id, err
	})
	reg("workers.deletePayment", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		a.audit(ctx, "worker.payment.delete", "worker_payments", in.ID, "")
		return true, a.st.DeleteWorkerPayment(ctx, in.ID)
	})
	reg("workers.ledger", "owner", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			ID   int64  `json:"id"`
			From string `json:"from"`
			To   string `json:"to"`
		}](p)
		if err != nil {
			return nil, err
		}
		return a.st.WorkerLedger(ctx, in.ID, in.From, in.To)
	})

	// ----- expenses & reports -----
	reg("expenses.list", "owner", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct{ From, To string }](p)
		if err != nil {
			return nil, err
		}
		return a.st.Expenses(ctx, in.From, in.To)
	})
	reg("expenses.save", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		e, err := decode[store.Expense](p)
		if err != nil {
			return nil, err
		}
		return a.st.SaveExpense(ctx, a.uid(), e)
	})
	reg("expenses.delete", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[idParam](p)
		if err != nil {
			return nil, err
		}
		a.audit(ctx, "expense.delete", "expenses", in.ID, "")
		return true, a.st.DeleteExpense(ctx, in.ID)
	})
	reg("reports.get", "owner", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct{ From, To string }](p)
		if err != nil {
			return nil, err
		}
		return a.st.BuildReport(ctx, in.From, in.To)
	})
	reg("files.saveCSV", "any", false, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct{ Name, Text string }](p)
		if err != nil {
			return nil, err
		}
		name := safeName(in.Name, "export") + ".csv"
		if len(in.Text) > 20<<20 {
			return nil, uerr("err_too_big")
		}
		return a.saveBytes("Save CSV", name, "CSV file", "csv", append([]byte("\ufeff"), in.Text...))
	})

	// ----- users & log -----
	reg("users.list", "owner", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		return a.st.Users(ctx)
	})
	reg("users.save", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		u, err := decode[store.UserInput](p)
		if err != nil {
			return nil, err
		}
		id, err := a.st.SaveUser(ctx, u)
		if err == nil {
			a.audit(ctx, "user.save", "users", id, u.Name+" "+u.Role)
		}
		return id, err
	})
	reg("users.resetRecovery", "owner", true, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		a.audit(ctx, "recovery.reset", "settings", 0, "")
		return a.st.ResetRecoveryKey(ctx)
	})
	reg("audit.list", "owner", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		return a.st.AuditList(ctx, 500)
	})

	// ----- backup -----
	reg("backup.list", "owner", false, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		last, _ := a.st.Setting(ctx, "last_backup")
		return map[string]any{"dir": a.BackupDir(ctx), "last": last, "files": store.ListBackups(a.BackupDir(ctx))}, nil
	})
	reg("backup.now", "owner", true, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		p, err := a.st.AutoBackup(ctx, a.BackupDir(ctx), true)
		if err != nil {
			return nil, uerr("err_backup")
		}
		a.audit(ctx, "backup", "", 0, filepath.Base(p))
		return filepath.Base(p), nil
	})
	reg("backup.saveAs", "owner", true, func(a *App, ctx context.Context, _ json.RawMessage) (any, error) {
		if a.Native == nil {
			return nil, uerr("err_no_dialog")
		}
		name := "CoachproTailor-" + a.Now().Format("2006-01-02") + ".ctbak"
		ok, err := a.Native.SaveFile("Save backup", name, "Coachpro backup", "ctbak", func(path string) error { return a.st.BackupTo(ctx, path) })
		if err != nil {
			return nil, uerr("err_backup")
		}
		if ok {
			a.audit(ctx, "backup.copy", "", 0, "")
		}
		return ok, nil
	})
	reg("backup.setDir", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			Reset bool `json:"reset"`
		}](p)
		if err != nil {
			return nil, err
		}
		dir := ""
		if !in.Reset {
			if a.Native == nil {
				return nil, uerr("err_no_dialog")
			}
			if dir, err = a.Native.PickFolder("Backup folder"); err != nil || dir == "" {
				return false, err
			}
		}
		return true, a.st.SaveSettings(ctx, map[string]string{"backup_dir": dir})
	})
	reg("backup.restore", "owner", true, func(a *App, ctx context.Context, p json.RawMessage) (any, error) {
		in, err := decode[struct {
			Name string `json:"name"`
		}](p)
		if err != nil {
			return nil, err
		}
		var path string
		if in.Name != "" {
			if in.Name != filepath.Base(in.Name) || !strings.HasSuffix(in.Name, ".ctbak") {
				return nil, uerr("err_restore_file")
			}
			path = filepath.Join(a.BackupDir(ctx), in.Name)
		} else {
			if a.Native == nil {
				return nil, uerr("err_no_dialog")
			}
			if path, err = a.Native.OpenFile("Open backup", "Coachpro backup", "ctbak"); err != nil || path == "" {
				return false, err
			}
		}
		if err := a.restore(ctx, path); err != nil {
			return nil, err
		}
		return true, nil
	})
}

// restore replaces the shop's database with a backup file. A safety backup
// of the current data is made first, and the licence row of this computer
// is kept.
func (a *App) restore(ctx context.Context, src string) error {
	tmp := a.DBPath + ".restore"
	if err := copyFile(src, tmp, 2<<30); err != nil {
		return uerr("err_restore_file")
	}
	defer os.Remove(tmp)
	ok, err := store.IsCoachproDB(tmp)
	if err != nil || !ok {
		return uerr("err_restore_file")
	}
	lic, err := a.st.GetLicense(ctx)
	if err != nil {
		return err
	}
	if _, err := a.st.AutoBackup(ctx, a.BackupDir(ctx), true); err != nil {
		return uerr("err_backup")
	}
	if err := a.st.Close(); err != nil {
		return err
	}
	for _, sfx := range []string{"-wal", "-shm"} {
		_ = os.Remove(a.DBPath + sfx)
	}
	old := a.DBPath + ".before-restore"
	_ = os.Remove(old)
	_ = os.Rename(a.DBPath, old)
	if err := os.Rename(tmp, a.DBPath); err != nil {
		_ = os.Rename(old, a.DBPath)
		a.reopen()
		return err
	}
	st, err := store.Open(a.DBPath)
	if err != nil {
		_ = os.Remove(a.DBPath)
		_ = os.Rename(old, a.DBPath)
		a.reopen()
		return uerr("err_restore_file")
	}
	st.Now = func() time.Time { return a.Now() }
	a.st = st
	_ = os.Remove(old)
	if cur, err := a.st.GetLicense(ctx); err == nil {
		if lic.TrialStartedOn == "" || (cur.TrialStartedOn != "" && cur.TrialStartedOn < lic.TrialStartedOn) {
			lic.TrialStartedOn = cur.TrialStartedOn
		}
		if cur.LastSeenOn > lic.LastSeenOn {
			lic.LastSeenOn = cur.LastSeenOn
		}
	}
	_ = a.st.SaveLicense(ctx, lic)
	a.user = nil // log in again against the restored users
	a.refreshLicence(ctx, true)
	a.st.Audit(ctx, 0, "backup.restore", "", 0, filepath.Base(src))
	return nil
}

func (a *App) reopen() {
	if st, err := store.Open(a.DBPath); err == nil {
		st.Now = func() time.Time { return a.Now() }
		a.st = st
	}
}

func (a *App) saveBytes(title, name, filter, ext string, data []byte) (bool, error) {
	if a.Native == nil {
		return false, uerr("err_no_dialog")
	}
	return a.Native.SaveFile(title, name, filter, ext, func(path string) error { return os.WriteFile(path, data, 0o600) })
}

func readLimited(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New("too big")
	}
	return b, nil
}

func copyFile(src, dst string, max int64) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, max+1))
	if err == nil && n > max {
		err = errors.New("too big")
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

func safeName(s, def string) string {
	s = strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, s)
	if s == "" || len(s) > 60 {
		return def
	}
	return s
}

// waPhone turns a local number like 0300-1234567 into 923001234567.
func waPhone(p, cc string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, p)
	if cc == "" {
		cc = "92"
	}
	switch {
	case strings.HasPrefix(p, "+"):
	case strings.HasPrefix(digits, "00"):
		digits = digits[2:]
	case strings.HasPrefix(digits, "0"):
		digits = cc + digits[1:]
	case !strings.HasPrefix(digits, cc) && len(digits) <= 10:
		digits = cc + digits
	}
	if len(digits) < 8 || len(digits) > 15 {
		return ""
	}
	return digits
}
