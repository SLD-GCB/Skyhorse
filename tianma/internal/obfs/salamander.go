package obfs

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net"
	"sync"

	"golang.org/x/crypto/blake2b"
)

const (
	smPSKMinLen = 4
	smSaltLen   = 8
	smTagLen    = 16
	smKeyLen    = blake2b.Size256
)

var _ obfuscator = (*salamanderObfuscator)(nil)

var ErrPSKTooShort = fmt.Errorf("PSK must be at least %d bytes", smPSKMinLen)

// salamanderObfuscator is an obfuscator that obfuscates each packet with
// the BLAKE2b-256 hash of a pre-shared key combined with a random salt.
// Packet format: [8-byte salt][payload]
type salamanderObfuscator struct {
	PSK      []byte
	lk       sync.Mutex
	keyInput []byte
}

func newSalamanderObfuscator(psk []byte) (*salamanderObfuscator, error) {
	if len(psk) < smPSKMinLen {
		return nil, ErrPSKTooShort
	}
	pskCopy := append([]byte(nil), psk...)
	keyInput := make([]byte, len(pskCopy)+smSaltLen)
	copy(keyInput, pskCopy)
	return &salamanderObfuscator{
		PSK:      pskCopy,
		keyInput: keyInput,
	}, nil
}

// WrapPacketConnSalamander wraps conn with Salamander obfuscation: each
// outbound packet is XOR'd with BLAKE2b-256(PSK || random salt) and the
// 8-byte salt is prepended on the wire.
func WrapPacketConnSalamander(conn net.PacketConn, psk []byte) (net.PacketConn, error) {
	ob, err := newSalamanderObfuscator(psk)
	if err != nil {
		return nil, err
	}
	return wrapPacketConn(conn, ob), nil
}

func (o *salamanderObfuscator) Obfuscate(in, out []byte) int {
	outLen := smSaltLen + smTagLen + len(in)
	if len(out) < outLen {
		return 0
	}
	salt := out[:smSaltLen]
	if _, err := rand.Read(salt); err != nil {
		return 0
	}
	o.lk.Lock()
	key := o.keyLocked(salt)
	o.lk.Unlock()
	ciphertext := out[smSaltLen+smTagLen : outLen]
	for i, c := range in {
		ciphertext[i] = c ^ key[i%smKeyLen]
	}
	mac := hmac.New(sha256.New, key[:])
	_, _ = mac.Write(salt)
	_, _ = mac.Write(ciphertext)
	copy(out[smSaltLen:smSaltLen+smTagLen], mac.Sum(nil)[:smTagLen])
	return outLen
}

func (o *salamanderObfuscator) Deobfuscate(in, out []byte) int {
	if len(in) < smSaltLen+smTagLen+1 {
		return 0
	}
	outLen := len(in) - smSaltLen - smTagLen
	if len(out) < outLen {
		return 0
	}
	salt := in[:smSaltLen]
	tag := in[smSaltLen : smSaltLen+smTagLen]
	ciphertext := in[smSaltLen+smTagLen:]
	o.lk.Lock()
	key := o.keyLocked(salt)
	o.lk.Unlock()
	mac := hmac.New(sha256.New, key[:])
	_, _ = mac.Write(salt)
	_, _ = mac.Write(ciphertext)
	if subtle.ConstantTimeCompare(tag, mac.Sum(nil)[:smTagLen]) != 1 {
		return 0
	}
	for i, c := range ciphertext {
		out[i] = c ^ key[i%smKeyLen]
	}
	return outLen
}

func (o *salamanderObfuscator) keyLocked(salt []byte) [smKeyLen]byte {
	copy(o.keyInput[len(o.PSK):], salt[:smSaltLen])
	return blake2b.Sum256(o.keyInput)
}
