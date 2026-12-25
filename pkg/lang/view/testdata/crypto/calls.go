package fixture

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	digest "crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
)

const bits = 2048

func calls(key, data []byte, n int) {
	digest.New()
	digest.Sum(data)
	sha256.Sum256(data)
	sha512.New384()
	hmac.New(sha256.New, key)
	block, _ := aes.NewCipher(key)
	cipher.NewGCM(block)
	cipher.NewCTR(block, data)
	rsa.GenerateKey(rand.Reader, 2048)
	rsa.GenerateKey(rand.Reader, (0x1000))
	rsa.GenerateKey(rand.Reader, bits)
	rsa.GenerateKey(rand.Reader, n)
	rsa.GenerateMultiPrimeKey(rand.Reader, 3, 4_096)
	ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	h := (sha256.New224)
	_ = h
}
