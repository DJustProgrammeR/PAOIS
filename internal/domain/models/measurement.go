package models

import "time"

// RawMeasurement сохраняет различие между нулевым и отсутствующим значением.
type RawMeasurement struct {
	Altitude  *float64 `json:"altitude"`
	Longitude *float64 `json:"longitude"`
	Latitude  *float64 `json:"latitude"`
	Velocity  *float64 `json:"velocity"`
	Timestamp int64    `json:"timestamp"`
}

type Measurement struct {
	Timestamp time.Time `json:"timestamp"`
	Altitude  float64   `json:"altitude"`
	Longitude float64   `json:"longitude"`
	Latitude  float64   `json:"latitude"`
	Velocity  float64   `json:"velocity"`
}

type Field int

const (
	Altitude Field = iota
	Longitude
	Latitude
	Velocity
	FieldCount
)

type Reading struct {
	Value     float64
	Estimated bool
}
type ValidatedMeasurement struct {
	Timestamp time.Time
	Fields    [FieldCount]Reading
}

type EncryptedMeasurement struct {
	Timestamp time.Time
	Raw       [FieldCount][]byte
	Values    [FieldCount][]byte
}
