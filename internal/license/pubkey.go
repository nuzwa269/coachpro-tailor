package license

import "crypto/ed25519"

// pubKeySlot holds the seller's Ed25519 public key. The shipped exe has it
// empty; the seller's key generator writes the key into these bytes of the
// exe ("prepare app"), so the private key never leaves the seller's PC.
// Layout: 16-byte start marker, 32-byte key, 16-byte end marker.
var pubKeySlot = [64]byte{
	'C', 'P', 'T', '#', 'P', 'U', 'B', 'K', 'E', 'Y', '#', 'S', 'L', 'O', 'T', '<',
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	'>', 'T', 'O', 'L', 'S', '#', 'Y', 'E', 'K', 'B', 'U', 'P', '#', 'T', 'P', 'C',
}

// SlotStart and SlotEnd are the markers around the key inside the exe.
// They are copied from the slot at start-up rather than written as string
// literals, so the marker appears only once in the built exe.
var (
	SlotStart = append([]byte(nil), pubKeySlot[:16]...)
	SlotEnd   = append([]byte(nil), pubKeySlot[48:]...)
)

// PublicKey returns the built-in seller key (all zeros when not prepared).
func PublicKey() ed25519.PublicKey {
	k := make([]byte, 32)
	copy(k, pubKeySlot[16:48])
	return k
}
