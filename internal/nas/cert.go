package nas

import (
	"bytes"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	caChainFileName = "ca_chain.pem"
	renewalWindow   = 48 * time.Hour
)

// CertOptions 描述设备证书的读取条件。
type CertOptions struct {
	Dir string
	UID string
	DID string
}

// CertInfo 保存客户端证书与设备服务端校验所需的信息。
type CertInfo struct {
	Dir              string
	CertPath         string
	KeyPath          string
	CAPath           string
	UID              string
	DID              string
	Digest           string
	ClientCommonName string
	ServerName       string
	Subject          string
	Issuer           string
	NotBefore        time.Time
	NotAfter         time.Time
}

// DaysRemaining 返回距离证书到期的天数。
func (i CertInfo) DaysRemaining(now time.Time) int {
	if i.NotAfter.IsZero() {
		return 0
	}
	remaining := i.NotAfter.Sub(now)
	if remaining <= 0 {
		return int(remaining / (24 * time.Hour))
	}
	days := int(remaining / (24 * time.Hour))
	if remaining%(24*time.Hour) != 0 {
		days++
	}
	return days
}

// NeedsRenewal 报告证书是否进入续签提示区间。
func (i CertInfo) NeedsRenewal(now time.Time) bool {
	return !i.NotAfter.IsZero() && i.NotAfter.Sub(now) <= renewalWindow
}

// CertBundle 保存解析后的客户端证书、CA 与校验信息。
type CertBundle struct {
	Info          CertInfo
	Certificate   tls.Certificate
	Leaf          *x509.Certificate
	Roots         *x509.CertPool
	Intermediates *x509.CertPool
}

// TLSConfig 返回使用客户端证书与自定义服务端校验的 TLS 配置。
func (b *CertBundle) TLSConfig() *tls.Config {
	roots := b.Roots
	intermediates := b.Intermediates
	info := b.Info
	return &tls.Config{
		Certificates:       []tls.Certificate{b.Certificate},
		MinVersion:         tls.VersionTLS12,
		ServerName:         info.ServerName,
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			return verifyDeviceCertificate(rawCerts, roots, intermediates, info)
		},
	}
}

// LoadCertificate 从目录读取并解析设备证书。
func LoadCertificate(opts CertOptions) (*CertBundle, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		return nil, errors.New("证书目录为空")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("解析证书目录: %w", err)
	}
	candidates, err := discoverCertificates(absDir, strings.TrimSpace(opts.UID), strings.TrimSpace(opts.DID))
	if err != nil {
		return nil, err
	}
	if len(candidates) > 1 {
		names := make([]string, 0, len(candidates))
		for _, item := range candidates {
			names = append(names, item.uid+"_"+item.did)
		}
		return nil, fmt.Errorf("发现多组设备证书，请指定 CertUID 或 CertDID: %s", strings.Join(names, ", "))
	}
	candidate := candidates[0]
	certPEM, err := os.ReadFile(candidate.certPath)
	if err != nil {
		return nil, fmt.Errorf("读取客户端证书: %w", err)
	}
	keyPEM, err := os.ReadFile(candidate.keyPath)
	if err != nil {
		return nil, fmt.Errorf("读取客户端私钥: %w", err)
	}
	caPath := filepath.Join(absDir, caChainFileName)
	caPEM, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("读取 CA 证书链: %w", err)
	}
	certificate, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("加载客户端证书与私钥: %w", err)
	}
	if len(certificate.Certificate) == 0 {
		return nil, errors.New("客户端证书为空")
	}
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("解析客户端证书: %w", err)
	}
	certificate.Leaf = leaf
	digest := sha1Hex(candidate.did)
	clientCN := leaf.Subject.CommonName
	parts := strings.Split(clientCN, ".")
	if len(parts) < 4 || parts[0] != "nas" || parts[1] != candidate.uid || parts[2] != digest {
		return nil, fmt.Errorf("客户端证书 CN 与文件名不匹配: %s", clientCN)
	}
	caCerts, err := parsePEMCertificates(caPEM)
	if err != nil {
		return nil, err
	}
	roots, intermediates, err := buildCertPools(caCerts)
	if err != nil {
		return nil, err
	}
	info := CertInfo{
		Dir:              absDir,
		CertPath:         candidate.certPath,
		KeyPath:          candidate.keyPath,
		CAPath:           caPath,
		UID:              candidate.uid,
		DID:              candidate.did,
		Digest:           digest,
		ClientCommonName: clientCN,
		ServerName:       fmt.Sprintf("nas.%s.%s.0", candidate.uid, digest),
		Subject:          leaf.Subject.String(),
		Issuer:           leaf.Issuer.String(),
		NotBefore:        leaf.NotBefore,
		NotAfter:         leaf.NotAfter,
	}
	return &CertBundle{
		Info:          info,
		Certificate:   certificate,
		Leaf:          leaf,
		Roots:         roots,
		Intermediates: intermediates,
	}, nil
}

func verifyDeviceCertificate(rawCerts [][]byte, roots, intermediates *x509.CertPool, info CertInfo) error {
	if len(rawCerts) == 0 {
		return errors.New("设备未提供服务端证书")
	}
	leaf, err := x509.ParseCertificate(rawCerts[0])
	if err != nil {
		return fmt.Errorf("解析设备服务端证书: %w", err)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}); err != nil {
		return fmt.Errorf("校验设备服务端证书链: %w", err)
	}
	parts := strings.Split(leaf.Subject.CommonName, ".")
	if len(parts) < 4 || parts[0] != "nas" || parts[1] != info.UID || parts[2] != info.Digest || parts[len(parts)-1] != "0" {
		return fmt.Errorf("设备服务端证书 CN 校验失败: %s", leaf.Subject.CommonName)
	}
	return nil
}

type certCandidate struct {
	uid      string
	did      string
	certPath string
	keyPath  string
}

func discoverCertificates(dir, wantUID, wantDID string) ([]certCandidate, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("读取证书目录 %s: %w", dir, err)
	}
	var candidates []certCandidate
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, "_cert.pem") {
			continue
		}
		base := strings.TrimSuffix(name, "_cert.pem")
		parts := strings.Split(base, "_")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			continue
		}
		if wantUID != "" && parts[0] != wantUID {
			continue
		}
		if wantDID != "" && parts[1] != wantDID {
			continue
		}
		candidates = append(candidates, certCandidate{
			uid:      parts[0],
			did:      parts[1],
			certPath: filepath.Join(dir, name),
			keyPath:  filepath.Join(dir, parts[0]+"_"+parts[1]+"_private_key.pem"),
		})
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].certPath < candidates[j].certPath
	})
	if len(candidates) == 0 {
		return nil, fmt.Errorf("证书目录 %s 中没有匹配的 *_cert.pem 与私钥文件", dir)
	}
	return candidates, nil
}

func parsePEMCertificates(data []byte) ([]*x509.Certificate, error) {
	var certs []*x509.Certificate
	rest := data
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("解析 CA 证书: %w", err)
		}
		certs = append(certs, cert)
	}
	if len(certs) == 0 {
		return nil, errors.New("CA 证书链为空")
	}
	return certs, nil
}

func buildCertPools(certs []*x509.Certificate) (*x509.CertPool, *x509.CertPool, error) {
	roots := x509.NewCertPool()
	intermediates := x509.NewCertPool()
	rootCount := 0
	for _, cert := range certs {
		if bytes.Equal(cert.RawSubject, cert.RawIssuer) && cert.CheckSignatureFrom(cert) == nil {
			roots.AddCert(cert)
			rootCount++
			continue
		}
		intermediates.AddCert(cert)
	}
	if rootCount == 0 {
		last := certs[len(certs)-1]
		roots.AddCert(last)
		intermediates = x509.NewCertPool()
		for _, cert := range certs[:len(certs)-1] {
			intermediates.AddCert(cert)
		}
	}
	return roots, intermediates, nil
}

func sha1Hex(value string) string {
	sum := sha1.Sum([]byte(value))
	return hex.EncodeToString(sum[:])
}

// CertStore 缓存证书并在文件变化时重新加载。
type CertStore struct {
	mu          sync.RWMutex
	opts        CertOptions
	bundle      *CertBundle
	fingerprint string
}

// NewCertStore 加载证书并创建证书存储。
func NewCertStore(opts CertOptions) (*CertStore, error) {
	opts.Dir = strings.TrimSpace(opts.Dir)
	opts.UID = strings.TrimSpace(opts.UID)
	opts.DID = strings.TrimSpace(opts.DID)
	bundle, err := LoadCertificate(opts)
	if err != nil {
		return nil, err
	}
	return &CertStore{
		opts:        opts,
		bundle:      bundle,
		fingerprint: certificateFingerprint(bundle.Info),
	}, nil
}

// Bundle 返回当前证书集合。
func (s *CertStore) Bundle() *CertBundle {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.bundle
}

// ReloadIfChanged 在证书文件变化时重新加载并返回是否发生重载。
func (s *CertStore) ReloadIfChanged() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if certificateFingerprint(s.bundle.Info) == s.fingerprint {
		return false, nil
	}
	bundle, err := LoadCertificate(s.opts)
	if err != nil {
		return false, err
	}
	s.bundle = bundle
	s.fingerprint = certificateFingerprint(bundle.Info)
	return true, nil
}

// Reload 强制重新加载证书。
func (s *CertStore) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	bundle, err := LoadCertificate(s.opts)
	if err != nil {
		return err
	}
	s.bundle = bundle
	s.fingerprint = certificateFingerprint(bundle.Info)
	return nil
}

func certificateFingerprint(info CertInfo) string {
	paths := []string{info.CertPath, info.KeyPath, info.CAPath}
	parts := make([]string, 0, len(paths))
	for _, path := range paths {
		fileInfo, err := os.Stat(path)
		if err != nil {
			parts = append(parts, path+"|missing")
			continue
		}
		parts = append(parts, fmt.Sprintf("%s|%d|%d", path, fileInfo.Size(), fileInfo.ModTime().UnixNano()))
	}
	return strings.Join(parts, ";")
}
