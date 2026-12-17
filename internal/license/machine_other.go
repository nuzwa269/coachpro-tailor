//go:build !windows

package license

import "os"

// MachineCode on non-Windows systems is only used for development tests.
func MachineCode() string {
	h, _ := os.Hostname()
	id, _ := os.ReadFile("/etc/machine-id")
	return MachineCodeFrom(string(id), h)
}
