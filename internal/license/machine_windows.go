//go:build windows

package license

import (
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// MachineCode builds the code from Windows' MachineGuid and the serial
// number of the C: drive's volume. Changing RAM, printer or screen does not
// change it; reinstalling Windows or formatting C: does.
func MachineCode() string {
	guid := ""
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY); err == nil {
		guid, _, _ = k.GetStringValue("MachineGuid")
		k.Close()
	}
	return MachineCodeFrom(strings.ToLower(strings.TrimSpace(guid)), volumeSerial())
}

func volumeSerial() string {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	proc := kernel32.NewProc("GetVolumeInformationW")
	root, _ := syscall.UTF16PtrFromString(`C:\`)
	var serial uint32
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(root)), 0, 0, uintptr(unsafe.Pointer(&serial)), 0, 0, 0, 0)
	if r == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(serial), 16)
}
