package hub

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/nikpsov/keenloom/internal/config"
)

// GenerateWGKeyPair генерирует пару ключей WireGuard (X25519) в стандартном base64-формате
// исключительно средствами стандартной библиотеки Go (CGO_ENABLED=0).
func GenerateWGKeyPair() (privB64, pubB64 string, err error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(priv.Bytes()),
		base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()),
		nil
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func randomToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// EnsureHubTLS создаёт (если отсутствует) самоподписанный TLS-сертификат для внутреннего Control API Хаба
// и возвращает пути к cert/key и SHA-256 SPKI pin (base64).
func EnsureHubTLS(stateDir, hubTunIP string) (certPath, keyPath, spkiPin string, err error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return "", "", "", err
	}
	certPath = filepath.Join(stateDir, "ctrl.crt")
	keyPath = filepath.Join(stateDir, "ctrl.key")

	if certPEM, errRead := os.ReadFile(certPath); errRead == nil {
		if _, errKey := os.Stat(keyPath); errKey == nil {
			if pin, errPin := spkiPinFromPEM(certPEM); errPin == nil {
				return certPath, keyPath, pin, nil
			}
		}
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", "", fmt.Errorf("generate hub tls key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", "", "", err
	}
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "keenloom-hub-control"},
		NotBefore:    time.Now().Add(-1 * time.Hour),
		NotAfter:     time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	if ip := net.ParseIP(hubTunIP).To4(); ip != nil {
		tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
	}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return "", "", "", fmt.Errorf("create hub tls cert: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", "", "", err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	if err := config.WriteFileAtomic(certPath, certPEM, 0o600); err != nil {
		return "", "", "", err
	}
	if err := config.WriteFileAtomic(keyPath, keyPEM, 0o600); err != nil {
		return "", "", "", err
	}
	pin, err := spkiPinFromPEM(certPEM)
	if err != nil {
		return "", "", "", err
	}
	return certPath, keyPath, pin, nil
}

func spkiPinFromPEM(certPEM []byte) (string, error) {
	blk, _ := pem.Decode(certPEM)
	if blk == nil {
		return "", errors.New("invalid PEM certificate")
	}
	cert, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		return "", err
	}
	return spkiPinFromCert(cert), nil
}

func spkiPinFromCert(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return base64.StdEncoding.EncodeToString(sum[:])
}
