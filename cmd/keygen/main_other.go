//go:build !windows

// The key maker is a Windows program; this stub keeps "go build ./..." working elsewhere.
package main

import "fmt"

func main() { fmt.Println("Coachpro Key Maker is a Windows program.") }
