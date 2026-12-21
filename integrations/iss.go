package integrations

import (
	"PAOIS/internal/domain/models"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type ISSClient struct {
	URL  string
	HTTP *http.Client
}

func (c *ISSClient) Fetch() (models.RawMeasurement, error) {
	var raw models.RawMeasurement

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

	return raw, nil
}
