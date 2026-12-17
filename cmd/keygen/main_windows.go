//go:build windows

// Coachpro Key Maker: the seller's tool that makes licence keys.
// It is never given to shops.
package main

import (
	"os"
	"path/filepath"

	"coachpro/internal/keygen"
	"coachpro/internal/winhost"
	kgweb "coachpro/web/keygen"
)

const title = "Coachpro Tailor — Key Maker"

func main() {
	if !winhost.SingleInstance("CoachproKeygen") {
		winhost.MessageBox(title, "The key maker is already open.")
		return
	}
	base, err := os.UserConfigDir() // %APPDATA%
	if err != nil {
		winhost.MessageBox(title, err.Error())
		return
	}
	dir := filepath.Join(base, "CoachproKeygen")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		winhost.MessageBox(title, err.Error())
		return
	}
	svc := keygen.NewService(dir, winhost.Native{})
	err = winhost.Run(winhost.Options{Title: title, Files: kgweb.UI(), API: svc.CallJSON,
		WebViewDir: filepath.Join(dir, "webview"), Width: 1100, Height: 780})
	if err != nil {
		winhost.MessageBox(title, err.Error())
	}
}
