package securetransport

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"strings"
)

type EncryptedPacket struct {
	Alg          string `json:"alg"`
	KeyID        string `json:"key_id"`
	EncryptedKey string `json:"encrypted_key"`
	IV           string `json:"iv"`
	Ciphertext   string `json:"ciphertext"`
}

type PublicConfig struct {
	Enabled   bool   `json:"enabled"`
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"key_id"`
	PublicKey string `json:"public_key"`
}

type service struct {
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	keyID      string
}

var defaultService *service

func Init(privateKeyPEM string) error {
	privateKeyPEM = strings.TrimSpace(privateKeyPEM)
	if privateKeyPEM == "" {
		privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return fmt.Errorf("generate transport rsa key failed: %w", err)
		}
		defaultService = buildService(privateKey)
		return nil
	}

	privateKey, err := parseRSAPrivateKey([]byte(privateKeyPEM))
	if err != nil {
		return fmt.Errorf("parse transport private key failed: %w", err)
	}
	defaultService = buildService(privateKey)
	return nil
}

func Public() PublicConfig {
	if defaultService == nil || defaultService.publicKey == nil {
		return PublicConfig{
			Enabled:   false,
			Algorithm: "RSA-OAEP-256+A256GCM",
		}
	}

	publicDER, _ := x509.MarshalPKIXPublicKey(defaultService.publicKey)
	return PublicConfig{
		Enabled:   true,
		Algorithm: "RSA-OAEP-256+A256GCM",
		KeyID:     defaultService.keyID,
		PublicKey: base64.StdEncoding.EncodeToString(publicDER),
	}
}

func DecryptJSON(packet EncryptedPacket, dest interface{}) error {
	if defaultService == nil || defaultService.privateKey == nil {
		return fmt.Errorf("secure transport is not initialized")
	}
	if strings.TrimSpace(packet.EncryptedKey) == "" || strings.TrimSpace(packet.IV) == "" || strings.TrimSpace(packet.Ciphertext) == "" {
		return fmt.Errorf("encrypted packet is incomplete")
	}

	encryptedKey, err := base64.StdEncoding.DecodeString(packet.EncryptedKey)
	if err != nil {
		return fmt.Errorf("decode encrypted key failed: %w", err)
	}
	iv, err := base64.StdEncoding.DecodeString(packet.IV)
	if err != nil {
		return fmt.Errorf("decode iv failed: %w", err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(packet.Ciphertext)
	if err != nil {
		return fmt.Errorf("decode ciphertext failed: %w", err)
	}

	rawKey, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, defaultService.privateKey, encryptedKey, nil)
	if err != nil {
		return fmt.Errorf("decrypt packet key failed: %w", err)
	}

	plaintext, err := decryptAESGCM(rawKey, iv, ciphertext)
	if err != nil {
		return fmt.Errorf("decrypt packet payload failed: %w", err)
	}
	if err := json.Unmarshal(plaintext, dest); err != nil {
		return fmt.Errorf("decode packet payload failed: %w", err)
	}
	return nil
}

func buildService(privateKey *rsa.PrivateKey) *service {
	publicDER, _ := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	keyHash := sha256.Sum256(publicDER)
	return &service{
		privateKey: privateKey,
		publicKey:  &privateKey.PublicKey,
		keyID:      base64.RawURLEncoding.EncodeToString(keyHash[:8]),
	}
}

func parseRSAPrivateKey(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("pem decode failed")
	}

	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if privateKey, ok := parsed.(*rsa.PrivateKey); ok {
			return privateKey, nil
		}
		return nil, fmt.Errorf("private key is not rsa")
	}

	privateKey, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	return privateKey, nil
}

func decryptAESGCM(rawKey, iv, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(rawKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, iv, ciphertext, nil)
}
