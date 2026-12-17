// patchcheck checks that a built exe has exactly one key slot and can be
// prepared with a seller key (build-time check, not shipped).
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"

	"coachpro/internal/keygen"
	"coachpro/internal/license"
)

func main() {
	exe, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	fmt.Println("slot markers:", bytes.Count(exe, license.SlotStart))
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	out, err := keygen.PatchExe(exe, pub)
	if err != nil {
		panic(err)
	}
	k, _ := keygen.ExeKey(out)
	fmt.Println("patched ok:", bytes.Equal(k, pub))
	if len(os.Args) > 2 {
		os.WriteFile(os.Args[2], out, 0o755)
		fmt.Println("expect:", hex.EncodeToString(pub))
	}
}
