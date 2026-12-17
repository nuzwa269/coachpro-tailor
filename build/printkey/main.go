// printkey prints the built-in seller key; used only to test exe patching.
package main

import (
	"encoding/hex"
	"fmt"

	"coachpro/internal/license"
)

func main() { fmt.Println(hex.EncodeToString(license.PublicKey())) }
