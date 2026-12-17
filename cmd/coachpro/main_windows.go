//go:build windows

// Coachpro Tailor: the shop's desktop app (Windows).
package main

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"

	"coachpro/internal/api"
	"coachpro/internal/license"
	"coachpro/internal/winhost"
	"coachpro/web"
)

const (
	appName = "Coachpro Tailor"
	appID   = "CoachproTailor"
	dbName  = "shop.db"
)

// regMarker keeps the trial start date in the registry, so deleting the
// database does not give a new trial.
type regMarker struct{}

func (regMarker) Get() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\`+appID, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("TrialStart")
	return v
}

func (regMarker) Set(v string) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\`+appID, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_ = k.SetStringValue("TrialStart", v)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// dataDir picks where the shop database lives: an existing database wins;
// otherwise C:\ProgramData\CoachproTailor (shared by all Windows users of
// this computer), or the user's own AppData if that cannot be written.
func dataDir() (string, error) {
	shared := filepath.Join(os.Getenv("ProgramData"), appID)
	local := filepath.Join(os.Getenv("LOCALAPPDATA"), appID)
	if os.Getenv("ProgramData") == "" {
		shared = ""
	}
	for _, d := range []string{shared, local} {
		if d != "" && exists(filepath.Join(d, dbName)) {
			return d, nil
		}
	}
	if shared != "" && os.MkdirAll(shared, 0o700) == nil {
		test := filepath.Join(shared, ".write-test")
		if os.WriteFile(test, []byte("ok"), 0o600) == nil {
			_ = os.Remove(test)
			return shared, nil
		}
	}
	return local, os.MkdirAll(local, 0o700)
}

func main() {
	if !winhost.SingleInstance(appID) {
		winhost.MessageBox(appName, "Coachpro Tailor پہلے سے کھلا ہے۔\nCoachpro Tailor is already open.")
		return
	}
	dir, err := dataDir()
	if err != nil {
		winhost.MessageBox(appName, "Could not create the data folder: "+err.Error())
		return
	}
	app, err := api.Open(filepath.Join(dir, dbName), license.PublicKey(), license.MachineCode(), winhost.Native{}, regMarker{})
	if err != nil {
		winhost.MessageBox(appName, "Could not open the shop data ("+filepath.Join(dir, dbName)+"):\n"+err.Error())
		return
	}
	defer app.Close()
	app.StartupBackup()
	err = winhost.Run(winhost.Options{
		Title: appName, Files: web.Static(), API: app.CallJSON,
		WebViewDir: filepath.Join(os.Getenv("LOCALAPPDATA"), appID, "webview"),
		Width:      1360, Height: 840,
	})
	if err != nil {
		winhost.MessageBox(appName, err.Error())
	}
}
