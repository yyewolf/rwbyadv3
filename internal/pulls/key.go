package pulls

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"uuid"
)

// keyer turns a card's id into the pull's public key and back. The key is
// the id encrypted as one AES block: a pull has the same key on the live
// stream and in the older pages, and without the secret nothing links it to
// the card.
type keyer struct {
	block cipher.Block
}

// newKeyer derives the cipher from the secret. An empty one gives a random
// cipher, good for this process only.
func newKeyer(secret string) *keyer {
	k := sha256.Sum256([]byte("rwbyadv3 public pull keys\x00" + secret))
	if secret == "" {
		// rand.Read never fails: it crashes the program instead.
		_, _ = rand.Read(k[:])
	}
	block, err := aes.NewCipher(k[:])
	if err != nil {
		panic(err) // unreachable: the key is always 32 bytes
	}
	return &keyer{block: block}
}

// of is the public key of a card. A pull with no card id, which only an odd
// ledger row has, gets a random one so no two pulls ever share a key.
func (k *keyer) of(id uuid.UUID) string {
	if id == uuid.Nil() {
		id = uuid.New()
	}
	var out [aes.BlockSize]byte
	k.block.Encrypt(out[:], id[:])
	return hex.EncodeToString(out[:])
}

// cardID reads a public key back. False when it is not shaped like one; a
// made-up key of the right shape decrypts to an id no card has.
func (k *keyer) cardID(key string) (uuid.UUID, bool) {
	b, err := hex.DecodeString(key)
	if err != nil || len(b) != aes.BlockSize {
		return uuid.Nil(), false
	}
	var id uuid.UUID
	k.block.Decrypt(id[:], b)
	return id, true
}
