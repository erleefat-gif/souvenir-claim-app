package securedata

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
)

const encryptedPrefix = "enc:v1:"

type service struct {
	gcm cipher.AEAD
}

var defaultService *service

func Init(primarySecret, fallbackSecret string) error {
	secret := strings.TrimSpace(primarySecret)
	if secret == "" {
		secret = strings.TrimSpace(fallbackSecret)
	}
	if secret == "" {
		return fmt.Errorf("submission encryption secret is empty")
	}

	key := sha256.Sum256([]byte(secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return fmt.Errorf("create aes cipher failed: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return fmt.Errorf("create aes-gcm failed: %w", err)
	}

	defaultService = &service{gcm: gcm}
	return nil
}

func EncryptString(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	if IsEncryptedString(value) {
		return value, nil
	}
	if defaultService == nil {
		return "", fmt.Errorf("securedata service is not initialized")
	}

	nonce := make([]byte, defaultService.gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce failed: %w", err)
	}

	ciphertext := defaultService.gcm.Seal(nil, nonce, []byte(value), nil)
	payload := append(nonce, ciphertext...)
	return encryptedPrefix + base64.StdEncoding.EncodeToString(payload), nil
}

func DecryptString(value string) (string, error) {
	if value == "" || !IsEncryptedString(value) {
		return value, nil
	}
	if defaultService == nil {
		return "", fmt.Errorf("securedata service is not initialized")
	}

	encoded := strings.TrimPrefix(value, encryptedPrefix)
	payload, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode encrypted payload failed: %w", err)
	}

	nonceSize := defaultService.gcm.NonceSize()
	if len(payload) < nonceSize {
		return "", fmt.Errorf("encrypted payload is too short")
	}

	nonce := payload[:nonceSize]
	ciphertext := payload[nonceSize:]
	plaintext, err := defaultService.gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt payload failed: %w", err)
	}

	return string(plaintext), nil
}

func IsEncryptedString(value string) bool {
	return strings.HasPrefix(strings.TrimSpace(value), encryptedPrefix)
}

func EncryptExistingSubmissions(db *sql.DB) error {
	rows, err := db.Query(`SELECT id, model, name, employee_id, phone, address, COALESCE(prize_name, '') FROM souvenirs`)
	if err != nil {
		return fmt.Errorf("query legacy submissions failed: %w", err)
	}
	defer rows.Close()

	type legacyRow struct {
		ID         int
		Model      string
		Name       string
		EmployeeID string
		Phone      string
		Address    string
		PrizeName  string
	}

	pending := make([]legacyRow, 0)
	for rows.Next() {
		var row legacyRow
		if err := rows.Scan(&row.ID, &row.Model, &row.Name, &row.EmployeeID, &row.Phone, &row.Address, &row.PrizeName); err != nil {
			return fmt.Errorf("scan legacy submission failed: %w", err)
		}
		if IsEncryptedString(row.Model) &&
			IsEncryptedString(row.Name) &&
			IsEncryptedString(row.EmployeeID) &&
			IsEncryptedString(row.Phone) &&
			(row.Address == "" || IsEncryptedString(row.Address)) &&
			(row.PrizeName == "" || IsEncryptedString(row.PrizeName)) {
			continue
		}
		pending = append(pending, row)
	}

	for _, row := range pending {
		model, err := EncryptString(row.Model)
		if err != nil {
			return err
		}
		name, err := EncryptString(row.Name)
		if err != nil {
			return err
		}
		employeeID, err := EncryptString(row.EmployeeID)
		if err != nil {
			return err
		}
		phone, err := EncryptString(row.Phone)
		if err != nil {
			return err
		}
		address, err := EncryptString(row.Address)
		if err != nil {
			return err
		}
		prizeName, err := EncryptString(row.PrizeName)
		if err != nil {
			return err
		}

		if _, err := db.Exec(
			`UPDATE souvenirs
			 SET model = ?, name = ?, employee_id = ?, phone = ?, address = ?, prize_name = ?
			 WHERE id = ?`,
			model,
			name,
			employeeID,
			phone,
			address,
			nullIfEmpty(prizeName),
			row.ID,
		); err != nil {
			return fmt.Errorf("migrate legacy submission %d failed: %w", row.ID, err)
		}
	}

	return nil
}

func nullIfEmpty(value string) interface{} {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}
