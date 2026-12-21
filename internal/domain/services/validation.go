package services

import (
	"PAOIS/internal/domain/models"
	"errors"
	"fmt"
	"math"
	"time"
)

var ErrInvalidResponse = errors.New("ISS API response contained an invalid timestamp")

type Validator struct {
	History HistoricalAverage
}

// Validate заменяет пропуски средними значениями, сохраняя признак такой замены.
func (v Validator) Validate(raw models.RawMeasurement) (models.ValidatedMeasurement, error) {
	if raw.Timestamp <= 0 {
		return models.ValidatedMeasurement{}, ErrInvalidResponse
	}

	fields := [models.FieldCount]struct {
		name     string
		raw      *float64
		min, max float64
	}{
		models.Altitude:  {"altitude", raw.Altitude, 100, 1000},
		models.Longitude: {"longitude", raw.Longitude, -180, 180},
		models.Latitude:  {"latitude", raw.Latitude, -90, 90},
		models.Velocity:  {"velocity", raw.Velocity, 0, 50000},
	}

	result := models.ValidatedMeasurement{Timestamp: time.Unix(raw.Timestamp, 0).UTC()}
	for index, field := range fields {
		reading := &result.Fields[index]
		if field.raw == nil || !finite(*field.raw) {
			value, err := v.History.Average(models.Field(index))
			if err != nil {
				return models.ValidatedMeasurement{}, fmt.Errorf("missing %s: %w", field.name, err)
			}

			reading.Value = value
			reading.Estimated = true
		} else {
			reading.Value = *field.raw
		}

		if !finite(reading.Value) || reading.Value < field.min || reading.Value > field.max {
			return models.ValidatedMeasurement{}, fmt.Errorf("ISS API: %s out of range", field.name)
		}
	}

	return result, nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
