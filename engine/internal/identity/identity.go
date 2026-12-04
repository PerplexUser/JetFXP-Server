package identity

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"golang.org/x/crypto/ssh"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/platform"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Bundle struct {
	Kind        string `json:"kind"`
	Private     []byte `json:"private"`
	Certificate []byte `json:"certificate,omitempty"`
}
type Info struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Fingerprint string    `json:"fingerprint"`
	Public      string    `json:"public"`
	Names       []string  `json:"names,omitempty"`
	Expires     time.Time `json:"expires,omitempty"`
}
type Store struct{ Dir string }

func (s Store) save(b Bundle) (Info, error) {
	id := config.ID()
	raw, e := json.Marshal(b)
	if e != nil {
		return Info{}, e
	}
	raw, e = platform.Protect(raw)
	if e != nil {
		return Info{}, e
	}
	if e = os.MkdirAll(s.Dir, 0700); e != nil {
		return Info{}, e
	}
	if e = platform.SecureDir(s.Dir); e != nil {
		return Info{}, e
	}
	if e = config.Atomic(filepath.Join(s.Dir, id+".key"), raw); e != nil {
		return Info{}, e
	}
	return s.Info(id)
}
func (s Store) load(id string) (Bundle, error) {
	if !config.ValidID(id) {
		return Bundle{}, errors.New("missing or invalid identity")
	}
	raw, e := os.ReadFile(filepath.Join(s.Dir, id+".key"))
	if e != nil {
		return Bundle{}, e
	}
	raw, e = platform.Unprotect(raw)
	if e != nil {
		return Bundle{}, errors.New("private key cannot be decrypted by this account on this machine")
	}
	var b Bundle
	e = json.Unmarshal(raw, &b)
	return b, e
}
func (s Store) Generate(kind string, names []string) (Info, error) {
	if kind == "SSH" {
		_, key, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return Info{}, e
		}
		block, e := ssh.MarshalPrivateKey(key, "JetFXP-Server")
		if e != nil {
			return Info{}, e
		}
		return s.save(Bundle{Kind: kind, Private: pem.EncodeToMemory(block)})
	}
	if kind != "TLS" || len(names) == 0 {
		return Info{}, errors.New("TLS requires at least one hostname or IP SAN")
	}
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return Info{}, e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return Info{}, e
	}
	cert := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: names[0], Organization: []string{"JetFXP-Server"}}, NotBefore: time.Now().Add(-5 * time.Minute), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	for _, n := range names {
		if n == "" || strings.ContainsAny(n, "\x00\r\n /\\") {
			return Info{}, errors.New("invalid SAN")
		}
		if ip := net.ParseIP(n); ip != nil {
			cert.IPAddresses = append(cert.IPAddresses, ip)
		} else {
			cert.DNSNames = append(cert.DNSNames, n)
		}
	}
	der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if e != nil {
		return Info{}, e
	}
	priv, e := x509.MarshalPKCS8PrivateKey(key)
	if e != nil {
		return Info{}, e
	}
	return s.save(Bundle{kind, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: priv}), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})})
}
func (s Store) Import(kind, private, certificate string) (Info, error) {
	b := Bundle{Kind: kind, Private: []byte(private), Certificate: []byte(certificate)}
	switch kind {
	case "TLS":
		if _, e := tlsConfig(b); e != nil {
			return Info{}, e
		}
	case "SSH":
		key, e := ssh.ParsePrivateKey(b.Private)
		if e != nil {
			return Info{}, errors.New("invalid unencrypted PEM/OpenSSH private key")
		}
		if key.PublicKey().Type() != ssh.KeyAlgoED25519 {
			return Info{}, errors.New("host key must be Ed25519")
		}
	default:
		return Info{}, errors.New("unknown identity kind")
	}
	return s.save(b)
}
func tlsConfig(b Bundle) (*tls.Config, error) {
	pair, e := tls.X509KeyPair(b.Certificate, b.Private)
	if e != nil {
		return nil, errors.New("certificate and private key do not match")
	}
	leaf, e := x509.ParseCertificate(pair.Certificate[0])
	if e != nil {
		return nil, e
	}
	if time.Now().Before(leaf.NotBefore) || time.Now().After(leaf.NotAfter) || len(leaf.DNSNames)+len(leaf.IPAddresses) == 0 {
		return nil, errors.New("certificate must be valid and contain SANs")
	}
	return &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS13}, nil
}
func (s Store) TLS(id string) (*tls.Config, error) {
	b, e := s.load(id)
	if e != nil {
		return nil, e
	}
	if b.Kind != "TLS" {
		return nil, errors.New("wrong identity kind")
	}
	return tlsConfig(b)
}
func (s Store) SSH(id string) (ssh.Signer, error) {
	b, e := s.load(id)
	if e != nil {
		return nil, e
	}
	if b.Kind != "SSH" {
		return nil, errors.New("wrong identity kind")
	}
	return ssh.ParsePrivateKey(b.Private)
}
func (s Store) Info(id string) (Info, error) {
	b, e := s.load(id)
	if e != nil {
		return Info{}, e
	}
	i := Info{ID: id, Kind: b.Kind}
	if b.Kind == "SSH" {
		key, e := ssh.ParsePrivateKey(b.Private)
		if e != nil {
			return i, e
		}
		i.Fingerprint = ssh.FingerprintSHA256(key.PublicKey())
		i.Public = string(ssh.MarshalAuthorizedKey(key.PublicKey()))
		return i, nil
	}
	pair, e := tls.X509KeyPair(b.Certificate, b.Private)
	if e != nil {
		return i, e
	}
	cert, e := x509.ParseCertificate(pair.Certificate[0])
	if e != nil {
		return i, e
	}
	sum := sha256.Sum256(cert.Raw)
	i.Fingerprint = "SHA256:" + strings.ToUpper(hex.EncodeToString(sum[:]))
	i.Public = string(b.Certificate)
	i.Names = cert.DNSNames
	for _, ip := range cert.IPAddresses {
		i.Names = append(i.Names, ip.String())
	}
	i.Expires = cert.NotAfter
	return i, nil
}
