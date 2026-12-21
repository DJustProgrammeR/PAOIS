package services

import (
	"PAOIS/internal/domain/models"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strconv"
)

type Cipher struct{ aead cipher.AEAD }

func NewCipher(encryptionKey string) (*Cipher, error) {
	key := sha256.Sum256([]byte(encryptionKey))

	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	return &Cipher{aead: aead}, nil
}

func (c *Cipher) Encrypt(data models.ValidatedMeasurement) (models.EncryptedMeasurement, error) {
	result := models.EncryptedMeasurement{Timestamp: data.Timestamp}
	for field, reading := range data.Fields {
		var err error

		if !reading.Estimated {
			result.Raw[field], err = c.seal(reading.Value)
			if err != nil {
				return models.EncryptedMeasurement{}, err
			}
		}

		result.Values[field], err = c.seal(reading.Value)
		if err != nil {
			return models.EncryptedMeasurement{}, err
		}
	}

	return result, nil
}

func (c *Cipher) Decrypt(data models.EncryptedMeasurement) (models.Measurement, error) {
	item := models.Measurement{Timestamp: data.Timestamp.UTC()}

	targets := [models.FieldCount]*float64{models.Altitude: &item.Altitude, models.Longitude: &item.Longitude, models.Latitude: &item.Latitude, models.Velocity: &item.Velocity}
	for field, target := range targets {
		value, err := c.unseal(data.Values[field])
		if err != nil {
			return models.Measurement{}, err
		}

		*target = value
	}

	return item, nil
}

func (c *Cipher) seal(v float64) ([]byte, error) {
	plain := []byte(strconv.FormatFloat(v, 'f', 6, 64))

	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	return c.aead.Seal(nonce, nonce, plain, nil), nil
}

func (c *Cipher) unseal(v []byte) (float64, error) {
	n := c.aead.NonceSize()
	if len(v) < n {
		return 0, errors.New("invalid encrypted measurement")
	}

	b, err := c.aead.Open(nil, v[:n], v[n:], nil)
	if err != nil {
		return 0, err
	}

	return strconv.ParseFloat(string(b), 64)
}
