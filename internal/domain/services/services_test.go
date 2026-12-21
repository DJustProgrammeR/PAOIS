package services

import (
	"PAOIS/internal/domain/models"
	"errors"
	"testing"
)

type historyStub struct {
	values [][]byte
}

func (h historyStub) RecentValues(field models.Field, limit int) ([][]byte, error) {
	if field != models.Altitude || limit != 20 {
		return nil, errors.New("unexpected history request")
	}

	return h.values, nil
}

func TestMeasurementPipeline(t *testing.T) {
	c, err := NewCipher("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}

	var history historyStub

	for _, altitude := range []float64{400, 410} {
		value, err := c.seal(altitude)
		if err != nil {
			t.Fatal(err)
		}

		history.values = append(history.values, value)
	}

	v := Validator{History: HistoricalAverage{Source: history, Cipher: c}}
	latitude, longitude, speed := 0.0, -32.25, 27000.0
	raw := models.RawMeasurement{Timestamp: 123, Latitude: &latitude, Longitude: &longitude, Velocity: &speed}

	data, err := v.Validate(raw)
	if err != nil {
		t.Fatal(err)
	}

	record, err := c.Encrypt(data)
	if err != nil {
		t.Fatal(err)
	}

	if record.Raw[models.Altitude] != nil || len(record.Raw[models.Latitude]) == 0 {
		t.Fatal("missing and zero values must remain distinct")
	}

	item, err := c.Decrypt(record)
	if err != nil {
		t.Fatal(err)
	}

	if item.Timestamp.Unix() != 123 || item.Altitude != 405 || item.Latitude != latitude || item.Longitude != longitude || item.Velocity != speed {
		t.Fatalf("unexpected measurement: %+v", item)
	}

	record.Values[models.Latitude] = nil
	if _, err := c.Decrypt(record); err == nil {
		t.Fatal("expected decryption error")
	}
}

func TestInvalidMeasurements(t *testing.T) {
	v := Validator{History: HistoricalAverage{Source: historyStub{}}}

	raw := models.RawMeasurement{}
	if _, err := v.Validate(raw); !errors.Is(err, ErrInvalidResponse) {
		t.Fatal(err)
	}

	raw.Timestamp = 1
	if _, err := v.Validate(raw); err == nil {
		t.Fatal("missing field without history")
	}

	altitude, zero := 1001.0, 0.0

	raw.Altitude, raw.Latitude, raw.Longitude, raw.Velocity = &altitude, &zero, &zero, &zero
	if _, err := v.Validate(raw); err == nil {
		t.Fatal("altitude out of range")
	}
}
