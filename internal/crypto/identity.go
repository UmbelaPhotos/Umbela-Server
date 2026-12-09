package crypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"time"
)

const identifyContext = "umbela-identify-v2"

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
