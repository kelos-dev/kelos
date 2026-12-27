package agoratls

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testCertificate(t *testing.T, isCA bool) []byte {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), BasicConstraintsValid: true, IsCA: isCA}
	der, err := x509.CreateCertificate(rand.Reader, template, template, public, private)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestAgoraTrust(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	serverCA := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	transport, err := NewTransport(append(testCertificate(t, true), serverCA...))
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Transport: transport}
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	defaults, err := NewTransport(nil)
	if err != nil || defaults != http.DefaultTransport {
		t.Fatal("missing CA must retain system trust")
	}
	if resp, err := http.Get(server.URL); err == nil {
		resp.Body.Close()
		t.Fatal("Agora CA leaked into the default transport")
	} else if !errors.As(err, new(x509.UnknownAuthorityError)) {
		t.Fatal(err)
	}
}

func TestAgoraRejectsInvalidCABundles(t *testing.T) {
	ca := string(testCertificate(t, true))
	leaf := string(testCertificate(t, false))
	invalidDER := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("invalid")}))
	key := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("synthetic")}))
	for name, data := range map[string]string{
		"empty":         "",
		"invalid DER":   invalidDER,
		"leaf":          leaf,
		"leading text":  "extra\n" + ca,
		"private key":   ca + key,
		"malformed PEM": "-----BEGIN CERTIFICATE-----\nbad\n" + ca,
		"trailing text": ca + "extra",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NewTransport([]byte(data)); err == nil {
				t.Error("accepted invalid ca.crt")
			}
		})
	}
}
