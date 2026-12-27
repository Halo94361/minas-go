package nas

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type testCA struct {
	t          *testing.T
	uid        string
	did        string
	digest     string
	serverName string
	rootCert   *x509.Certificate
	rootKey    *ecdsa.PrivateKey
	intCert    *x509.Certificate
	intKey     *ecdsa.PrivateKey
	serial     int64
}

func newTestCA(t *testing.T) *testCA {
	t.Helper()
	now := time.Now()
	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate root key: %v", err)
	}
	rootTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test Root"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	rootDER, err := x509.CreateCertificate(rand.Reader, rootTemplate, rootTemplate, &rootKey.PublicKey, rootKey)
	if err != nil {
		t.Fatalf("create root certificate: %v", err)
	}
	rootCert, err := x509.ParseCertificate(rootDER)
	if err != nil {
		t.Fatalf("parse root certificate: %v", err)
	}
	intKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate intermediate key: %v", err)
	}
	intTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(2),
		Subject:               pkix.Name{CommonName: "Test Intermediate"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(180 * 24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	intDER, err := x509.CreateCertificate(rand.Reader, intTemplate, rootCert, &intKey.PublicKey, rootKey)
	if err != nil {
		t.Fatalf("create intermediate certificate: %v", err)
	}
	intCert, err := x509.ParseCertificate(intDER)
	if err != nil {
		t.Fatalf("parse intermediate certificate: %v", err)
	}
	uid := "123456789"
	did := "9876543210"
	digest := sha1Hex(did)
	return &testCA{
		t:          t,
		uid:        uid,
		did:        did,
		digest:     digest,
		serverName: "nas." + uid + "." + digest + ".0",
		rootCert:   rootCert,
		rootKey:    rootKey,
		intCert:    intCert,
		intKey:     intKey,
		serial:     100,
	}
}

func (ca *testCA) nextSerial() *big.Int {
	ca.serial++
	return big.NewInt(ca.serial)
}

func (ca *testCA) issueServerDER(cn string, notBefore, notAfter time.Time) ([]byte, *ecdsa.PrivateKey) {
	ca.t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		ca.t.Fatalf("generate server key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: ca.nextSerial(),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    notBefore,
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca.intCert, &key.PublicKey, ca.intKey)
	if err != nil {
		ca.t.Fatalf("create server certificate: %v", err)
	}
	return der, key
}

func (ca *testCA) caChainPEM() []byte {
	var out []byte
	for _, cert := range []*x509.Certificate{ca.intCert, ca.rootCert} {
		out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})...)
	}
	return out
}

func (ca *testCA) writeClientBundle(dir string) {
	ca.t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		ca.t.Fatalf("generate client key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: ca.nextSerial(),
		Subject:      pkix.Name{CommonName: "nas." + ca.uid + "." + ca.digest + ".2"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, ca.intCert, pub, ca.intKey)
	if err != nil {
		ca.t.Fatalf("create client certificate: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		ca.t.Fatalf("marshal client key: %v", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(filepath.Join(dir, ca.uid+"_"+ca.did+"_cert.pem"), certPEM, 0o600); err != nil {
		ca.t.Fatalf("write client certificate: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ca.uid+"_"+ca.did+"_private_key.pem"), keyPEM, 0o600); err != nil {
		ca.t.Fatalf("write client key: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, caChainFileName), ca.caChainPEM(), 0o600); err != nil {
		ca.t.Fatalf("write CA chain: %v", err)
	}
}

func (ca *testCA) serverTLSConfig() *tls.Config {
	ca.t.Helper()
	der, key := ca.issueServerDER(ca.serverName, time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour))
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		ca.t.Fatalf("marshal server key: %v", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		ca.t.Fatalf("load server key pair: %v", err)
	}
	return &tls.Config{Certificates: []tls.Certificate{cert}}
}
