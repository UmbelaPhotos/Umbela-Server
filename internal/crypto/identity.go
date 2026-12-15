package crypto

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"time"
)

const identifyContext = "umbela-identify-v2"
const loginContext = "umbela-login-v1"

// NewTLSCert returns a self-signed certificate and its key, both in DER.
func NewTLSCert() (cert, key []byte, err error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generating TLS key: %w", err)
	}
	template := &x509.Certificate{
		NotBefore: time.Now().AddDate(0, 0, -1),
		NotAfter:  time.Now().AddDate(10, 0, 0),
	}
	cert, err = x509.CreateCertificate(rand.Reader, template, template, &private.PublicKey, private)
	if err != nil {
		return nil, nil, fmt.Errorf("creating TLS certificate: %w", err)
	}
	key, err = x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return nil, nil, fmt.Errorf("encoding TLS key: %w", err)
	}
	return cert, key, nil
}

// IdentityProof ties the answer to Identify to the certificate of this server.
func IdentityProof(secret, nonce, cert []byte) []byte {
	certHash := sha256.Sum256(cert)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(identifyContext))
	mac.Write(nonce)
	mac.Write(certHash[:])
	return mac.Sum(nil)
}

// LoginKey is the signing key of a user, made of the KEK. The server only keeps
// its public half.
func LoginKey(KEK []byte) ed25519.PrivateKey {
	mac := hmac.New(sha256.New, KEK)
	mac.Write([]byte("login"))
	return ed25519.NewKeyFromSeed(mac.Sum(nil))
}

// LoginMessage is what the app signs to log in to this server.
func LoginMessage(nonce, cert []byte) []byte {
	certHash := sha256.Sum256(cert)
	message := append([]byte(loginContext), nonce...)
	return append(message, certHash[:]...)
}
