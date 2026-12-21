package services

import (
	"PAOIS/internal/domain/models"
	"errors"
)

type HistorySource interface {
	RecentValues(field models.Field, limit int) ([][]byte, error)
}

type HistoricalAverage struct {
	Source HistorySource
	Cipher *Cipher
}

func (h HistoricalAverage) Average(field models.Field) (float64, error) {
	const window = 20

	values, err := h.Source.RecentValues(field, window)
	if err != nil {
		return 0, err
	}

	if len(values) == 0 {
		return 0, errors.New("no previous measurements")
	}

	var total float64

	for _, encrypted := range values {
		value, err := h.Cipher.unseal(encrypted)
		if err != nil {
			return 0, err
		}

		total += value
	}

	return total / float64(len(values)), nil
}
