package integrations

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

var (
	ErrInvalidResponse = errors.New("ISS API response contained an invalid timestamp")
)

type ISSClient struct {
	URL  string
	HTTP *http.Client
}

// RawMeasurement сохраняет различие между нулевым и отсутствующим значением.
type RawMeasurement struct {
	Altitude  *float64 `json:"altitude"`
	Longitude *float64 `json:"longitude"`
	Latitude  *float64 `json:"latitude"`
	Velocity  *float64 `json:"velocity"`
	Timestamp int64    `json:"timestamp"`
}

func (c *ISSClient) Fetch() (RawMeasurement, error) {
	var raw RawMeasurement
	resp, err := c.HTTP.Get(c.URL)
	if err != nil {
		return raw, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return raw, fmt.Errorf("ISS API returned %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&raw); err != nil {
		return raw, err
	}
	if raw.Timestamp <= 0 {
		return raw, fmt.Errorf("%w: %s", resp.Body, ErrInvalidResponse)
	}

	return raw, nil
}
