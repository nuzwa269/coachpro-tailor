//go:build windows

package winhost

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/sqweek/dialog"
)

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	shell32         = syscall.NewLazyDLL("shell32.dll")
	procMessageBox  = user32.NewProc("MessageBoxW")
	procCreateMutex = kernel32.NewProc("CreateMutexW")
	procShellExec   = shell32.NewProc("ShellExecuteW")
)

// MessageBox shows a simple error box.
func MessageBox(title, text string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	procMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}

// SingleInstance reports whether this is the only running copy.
func SingleInstance(name string) bool {
	n, _ := syscall.UTF16PtrFromString("Local\\" + name + "-SingleInstance")
	h, _, err := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(n)))
	if h == 0 {
		return true
	}
	return err != syscall.Errno(183) // ERROR_ALREADY_EXISTS
}

// Native gives file dialogs and the browser to the app.
type Native struct{}

func onThread(f func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	f()
}

// SaveFile asks where to save, then calls write.
func (Native) SaveFile(title, defaultName, filterName, ext string, write func(path string) error) (bool, error) {
	var path string
	var err error
	onThread(func() {
		path, err = dialog.File().Title(title).Filter(filterName, ext).SetStartFile(defaultName).Save()
	})
	if errors.Is(err, dialog.ErrCancelled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !strings.HasSuffix(strings.ToLower(path), "."+ext) {
		path += "." + ext
	}
	return true, write(path)
}

// OpenFile asks for a file ("" when cancelled).
func (Native) OpenFile(title, filterName, ext string) (string, error) {
	var path string
	var err error
	onThread(func() { path, err = dialog.File().Title(title).Filter(filterName, ext).Load() })
	if errors.Is(err, dialog.ErrCancelled) {
		return "", nil
	}
	return path, err
}

// PickFolder asks for a folder ("" when cancelled).
func (Native) PickFolder(title string) (string, error) {
	var path string
	var err error
	onThread(func() { path, err = dialog.Directory().Title(title).Browse() })
	if errors.Is(err, dialog.ErrCancelled) {
		return "", nil
	}
	return path, err
}

// OpenURL opens an https address (WhatsApp links) in the default browser.
func (Native) OpenURL(u string) error {
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" || p.Host == "" {
		return errors.New("refused to open address")
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	target, _ := syscall.UTF16PtrFromString(p.String())
	r, _, _ := procShellExec.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	if r <= 32 {
		return errors.New("could not open the browser")
	}
	return nil
}

// Options describe one window.
type Options struct {
	Title         string
	Files         fs.FS
	API           APIFunc
	WebViewDir    string
	Width, Height int
}

// Run opens the window and blocks until it is closed.
func Run(o Options) error {
	srv, err := Serve(o.Files, o.API)
	if err != nil {
		return err
	}
	defer srv.Close()
	if err := os.MkdirAll(o.WebViewDir, 0o700); err != nil {
		return err
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		DataPath:  filepath.Clean(o.WebViewDir),
		WindowOptions: webview2.WindowOptions{
			Title:  o.Title,
			Width:  uint(o.Width),
			Height: uint(o.Height),
			IconId: 1,
			Center: true,
		},
	})
	if w == nil {
		return ErrNoWebView
	}
	defer w.Destroy()
	w.SetSize(1000, 640, webview2.HintMin)
	tok := srv.Token
	w.Bind("cpToken", func() string { return tok })
	w.Navigate(srv.URL)
	w.Run()
	return nil
}

// ErrNoWebView means the Edge WebView2 Runtime is missing.
var ErrNoWebView = errors.New("Microsoft Edge WebView2 Runtime is needed. It is free from Microsoft (search \"WebView2 Runtime\"). Install it, then open this app again.")
