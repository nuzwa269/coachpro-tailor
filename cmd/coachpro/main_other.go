//go:build !windows

// Coachpro Tailor runs on Windows only; use cmd/devserver to try the
// screens in a browser on other systems.
package main

import "fmt"

func main() {
	fmt.Println("Coachpro Tailor is a Windows app. For testing, run: go run ./cmd/devserver")
}
