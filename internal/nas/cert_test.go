package nas

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadCertificate(t *testing.T) {
	ca := newTestCA(t)
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	bundle, err := LoadCertificate(CertOptions{Dir: dir})
	if err != nil {
		t.Fatalf("LoadCertificate() error = %v", err)
	}
	if bundle.Info.UID != ca.uid || bundle.Info.DID != ca.did || bundle.Info.Digest != ca.digest {
		t.Fatalf("Info = %+v", bundle.Info)
	}
	if bundle.Info.ServerName != ca.serverName {
		t.Fatalf("ServerName = %q, want %q", bundle.Info.ServerName, ca.serverName)
	}
	if !strings.HasPrefix(bundle.Info.ClientCommonName, "nas."+ca.uid+"."+ca.digest+".") {
		t.Fatalf("ClientCommonName = %q", bundle.Info.ClientCommonName)
	}
}

func TestVerifyDeviceCertificate(t *testing.T) {
	ca := newTestCA(t)
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	bundle, err := LoadCertificate(CertOptions{Dir: dir})
	if err != nil {
		t.Fatalf("LoadCertificate() error = %v", err)
	}
	validDER, _ := ca.issueServerDER(ca.serverName, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err := verifyDeviceCertificate([][]byte{validDER}, bundle.Roots, bundle.Intermediates, bundle.Info); err != nil {
		t.Fatalf("valid certificate rejected: %v", err)
	}
	wrongTypeDER, _ := ca.issueServerDER("nas."+ca.uid+"."+ca.digest+".1", time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err := verifyDeviceCertificate([][]byte{wrongTypeDER}, bundle.Roots, bundle.Intermediates, bundle.Info); err == nil {
		t.Fatal("certificate with wrong CN suffix accepted")
	}
	wrongDigestDER, _ := ca.issueServerDER("nas."+ca.uid+".deadbeef.0", time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err := verifyDeviceCertificate([][]byte{wrongDigestDER}, bundle.Roots, bundle.Intermediates, bundle.Info); err == nil {
		t.Fatal("certificate with wrong CN digest accepted")
	}
	expiredDER, _ := ca.issueServerDER(ca.serverName, time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour))
	if err := verifyDeviceCertificate([][]byte{expiredDER}, bundle.Roots, bundle.Intermediates, bundle.Info); err == nil {
		t.Fatal("expired certificate accepted")
	}
	otherKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate other key: %v", err)
	}
	otherTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(9),
		Subject:               pkix.Name{CommonName: ca.serverName},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	otherDER, err := x509.CreateCertificate(rand.Reader, otherTemplate, otherTemplate, &otherKey.PublicKey, otherKey)
	if err != nil {
		t.Fatalf("create other certificate: %v", err)
	}
	if err := verifyDeviceCertificate([][]byte{otherDER}, bundle.Roots, bundle.Intermediates, bundle.Info); err == nil {
		t.Fatal("certificate from untrusted issuer accepted")
	}
}

func TestCertInfoRenewal(t *testing.T) {
	now := time.Now()
	info := CertInfo{NotAfter: now.Add(24 * time.Hour)}
	if !info.NeedsRenewal(now) {
		t.Fatal("NeedsRenewal() = false, want true within 48h")
	}
	if got := info.DaysRemaining(now); got != 1 {
		t.Fatalf("DaysRemaining() = %d, want 1", got)
	}
	info.NotAfter = now.Add(72 * time.Hour)
	if info.NeedsRenewal(now) {
		t.Fatal("NeedsRenewal() = true, want false outside 48h")
	}
	if got := info.DaysRemaining(now); got != 3 {
		t.Fatalf("DaysRemaining() = %d, want 3", got)
	}
}

func TestCertStoreReloadIfChanged(t *testing.T) {
	ca := newTestCA(t)
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	store, err := NewCertStore(CertOptions{Dir: dir})
	if err != nil {
		t.Fatalf("NewCertStore() error = %v", err)
	}
	firstSerial := store.Bundle().Leaf.SerialNumber
	changed, err := store.ReloadIfChanged()
	if err != nil {
		t.Fatalf("ReloadIfChanged() first error = %v", err)
	}
	if changed {
		t.Fatal("ReloadIfChanged() first = true, want false")
	}
	ca.writeClientBundle(dir)
	certPath := filepath.Join(dir, ca.uid+"_"+ca.did+"_cert.pem")
	future := time.Now().Add(time.Second)
	if err := os.Chtimes(certPath, future, future); err != nil {
		t.Fatalf("os.Chtimes() error = %v", err)
	}
	changed, err = store.ReloadIfChanged()
	if err != nil {
		t.Fatalf("ReloadIfChanged() second error = %v", err)
	}
	if !changed {
		t.Fatal("ReloadIfChanged() second = false, want true")
	}
	if store.Bundle().Leaf.SerialNumber.Cmp(firstSerial) == 0 {
		t.Fatal("reloaded certificate serial did not change")
	}
}

func TestLoadCertificateMissingDir(t *testing.T) {
	if _, err := LoadCertificate(CertOptions{Dir: filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("LoadCertificate(missing) error = nil, want error")
	}
}
