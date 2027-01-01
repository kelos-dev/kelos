package agoratls

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
)

// NewTransport uses system trust when ca is nil. A supplied bundle is scoped to Agora.
func NewTransport(ca []byte) (http.RoundTripper, error) {
	if ca == nil {
		return http.DefaultTransport, nil
	}

	roots := x509.NewCertPool()
	data := bytes.TrimSpace(ca)
	for {
		// The controller copies ca.crt into workload namespaces. Reject any
		// extra material, including text that pem.Decode would skip.
		block, rest := pem.Decode(data)
		if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 ||
			!bytes.HasPrefix(data, []byte("-----BEGIN CERTIFICATE-----")) ||
			bytes.Count(data[:len(data)-len(rest)], []byte("-----BEGIN")) != 1 {
			return nil, errors.New("Agora ca.crt must contain only PEM CA certificates")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil || !cert.IsCA {
			return nil, errors.New("invalid CA certificate in Agora ca.crt")
		}
		roots.AddCert(cert)
		data = bytes.TrimSpace(rest)
		if len(data) == 0 {
			break
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	return transport, nil
}
