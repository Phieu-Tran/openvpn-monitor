package app

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math/big"
	"net/http"
	"time"
)

// TLS between dash and agent, without certificate files: both hold the same token, so the
// agent's key is derived from it and the dash accepts that key only. Nobody without the token
// can pose as the agent, and the token itself is sent only after the key was checked.
// The public key can be used to test guesses of the token offline: it has to be random
// (openssl rand -hex 32), not a word someone chose.
func agentKey(token string) (ed25519.PrivateKey, error) {
	seed, err := hkdf.Key(sha256.New, []byte(token), nil, "ovpn-agent tls key v1", ed25519.SeedSize)
	if err != nil {
		return nil, err
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// ServerTLS is the agent's side.
func ServerTLS(token string) (*tls.Config, error) {
	key, err := agentKey(token)
	if err != nil {
		return nil, err
	}
	// Only the key counts: names and dates are not checked, so it never expires.
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Unix(0, 0), NotAfter: time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)}
	der, err := x509.CreateCertificate(nil, tmpl, tmpl, key.Public(), key)
	if err != nil {
		return nil, err
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}, nil
}

// Client calls agents: over https:// only the one whose key comes from token.
func Client(token string) *http.Client {
	return &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		IdleConnTimeout: 90 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS13,
			InsecureSkipVerify: true, // no CA and no names here: VerifyConnection checks the key instead
			VerifyConnection: func(cs tls.ConnectionState) error {
				want, err := agentKey(token)
				if err != nil {
					return err
				}
				got, ok := cs.PeerCertificates[0].PublicKey.(ed25519.PublicKey)
				if !ok || !bytes.Equal(got, want.Public().(ed25519.PublicKey)) {
					return errors.New("not the agent's key: agent.token differs between dash and agent, or something else answers at this address")
				}
				return nil
			},
		},
	}}
}
