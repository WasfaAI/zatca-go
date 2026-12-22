package cert

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"math/big"
	"testing"
)

func TestParseCertificateKeepsTrailingWhitespaceByte(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1)}
	var der []byte
	for range 10000 {
		der, err = x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		if len(bytes.TrimSpace(der)) != len(der) {
			break
		}
	}
	if len(bytes.TrimSpace(der)) == len(der) {
		t.Fatal("no certificate ending with a whitespace byte was generated")
	}

	token := base64.StdEncoding.EncodeToString([]byte(base64.StdEncoding.EncodeToString(der)))
	decoded, err := TokenToCertificateDER(token)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCertificate(decoded)
	if err != nil {
		t.Fatalf("a valid certificate was rejected: %v", err)
	}
	if !bytes.Equal(parsed.Raw, der) {
		t.Fatal("the certificate bytes changed")
	}
}
