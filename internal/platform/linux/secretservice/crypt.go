package secretservice

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"math/big"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// Algorithm is the name of the encrypted session of the Secret Service API that the client opens: Diffie-Hellman of RFC 2409's
// second Oakley group, HKDF-SHA256 and AES-128-CBC with PKCS#7 padding.
//
// Flutter: no counterpart
const Algorithm = "dh-ietf1024-sha256-aes128-cbc-pkcs7"

// oakley2 is the prime of the second Oakley group, RFC 2409 §6.2 (1024 bits); its generator is 2.
var oakley2 = func() *big.Int {
	p, ok := new(big.Int).SetString(""+
		"FFFFFFFFFFFFFFFFC90FDAA22168C234C4C6628B80DC1CD1"+
		"29024E088A67CC74020BBEA63B139B22514A08798E3404DD"+
		"EF9519B3CD3A431B302B0A6DF25F14374FE1356D6D51C245"+
		"E485B576625E7EC6F44C42E9A637ED6B0BFF5CB6F406B7ED"+
		"EE386BFB5A899FA5AE9F24117C4B1FE649286651ECE65381"+
		"FFFFFFFFFFFFFFFF", 16)
	if !ok {
		panic("secretservice: the prime of the Oakley group does not parse")
	}
	return p
}()

// primeBytes is the length of the prime in bytes: the shared secret is that long, with zeros in front, before HKDF reads it (as
// libsecret and GNOME Keyring make it).
const primeBytes = 128

// keyExchange is the client's half of the Diffie-Hellman exchange.
type keyExchange struct {
	private *big.Int
	public  []byte
}

// newKeyExchange makes a private exponent from crypto/rand and its public value.
func newKeyExchange() (*keyExchange, error) {
	// An exponent in [2, p-2].
	limit := new(big.Int).Sub(oakley2, big.NewInt(3))
	x, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, errors.NewErr(platform.TagSecureStorageFailed, err).SetMetadata("reason", "no random exponent")
	}
	x.Add(x, big.NewInt(2))
	pub := new(big.Int).Exp(big.NewInt(2), x, oakley2)
	return &keyExchange{private: x, public: pub.FillBytes(make([]byte, primeBytes))}, nil
}

// sessionKey makes the AES-128 key of the session from the service's public value.
func (k *keyExchange) sessionKey(peer []byte) ([]byte, error) {
	y := new(big.Int).SetBytes(peer)
	// A value outside [2, p-2] would give a secret that an attacker on the bus knows.
	if y.Cmp(big.NewInt(2)) < 0 || y.Cmp(new(big.Int).Sub(oakley2, big.NewInt(2))) > 0 {
		return nil, errors.New(platform.TagSecureStorageFailed, "the service's public value is out of range", "reason", "session", "length", len(peer))
	}
	shared := new(big.Int).Exp(y, k.private, oakley2).FillBytes(make([]byte, primeBytes))
	key, err := hkdf.Key(sha256.New, shared, nil, "", aes.BlockSize)
	clear(shared)
	if err != nil {
		return nil, errors.NewErr(platform.TagSecureStorageFailed, err).SetMetadata("reason", "no session key")
	}
	return key, nil
}

// encrypt encrypts a secret with the key of the session: a random IV (the secret's parameters) and the padded value.
func encrypt(key, plain []byte) (iv, sealed []byte, err error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, errors.NewErr(platform.TagSecureStorageFailed, err).SetMetadata("reason", "no cipher")
	}
	iv = make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return nil, nil, errors.NewErr(platform.TagSecureStorageFailed, err).SetMetadata("reason", "no IV")
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	sealed = make([]byte, len(plain)+pad)
	copy(sealed, plain)
	for i := len(plain); i < len(sealed); i++ {
		sealed[i] = byte(pad)
	}
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(sealed, sealed)
	return iv, sealed, nil
}

// decrypt decrypts a secret that the service sent with the key of the session. The checks name no byte of the secret.
func decrypt(key, iv, sealed []byte) ([]byte, error) {
	if len(iv) != aes.BlockSize {
		return nil, errors.New(platform.TagSecureStorageFailed, "the secret's parameters are not an IV", "reason", "decrypt", "length", len(iv))
	}
	if len(sealed) == 0 || len(sealed)%aes.BlockSize != 0 {
		return nil, errors.New(platform.TagSecureStorageFailed, "the secret is not whole blocks", "reason", "decrypt", "length", len(sealed))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errors.NewErr(platform.TagSecureStorageFailed, err).SetMetadata("reason", "no cipher")
	}
	plain := make([]byte, len(sealed))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, sealed)
	pad := int(plain[len(plain)-1])
	valid := pad >= 1 && pad <= aes.BlockSize
	for i := 0; valid && i < pad; i++ {
		valid = plain[len(plain)-1-i] == byte(pad)
	}
	if !valid {
		clear(plain)
		return nil, errors.New(platform.TagSecureStorageFailed, "the secret's padding is wrong", "reason", "decrypt")
	}
	return plain[:len(plain)-pad], nil
}
