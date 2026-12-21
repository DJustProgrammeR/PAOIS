package integrations

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type Repository struct {
	db   *sql.DB
	aead cipher.AEAD
}

var ErrDecrypt = errors.New("could not decrypt measurement")

type Measurement struct {
	Timestamp time.Time `json:"timestamp"`
	Altitude  float64   `json:"altitude"`
	Longitude float64   `json:"longitude"`
	Latitude  float64   `json:"latitude"`
	Velocity  float64   `json:"velocity"`
}

func OpenRepository(dsn, encryptionKey string) (*Repository, error) {
	key := sha256.Sum256([]byte(encryptionKey))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	db, err := openDatabase(dsn)
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Repository{db: db, aead: aead}, nil
}

func (r *Repository) Close() error { return r.db.Close() }

func openDatabase(dsn string) (*sql.DB, error) {
	var db *sql.DB
	var err error
	for i := 0; i < 30; i++ {
		db, err = sql.Open("mysql", dsn)
		if err == nil {
			err = db.Ping()
		}
		if err == nil {
			db.SetMaxOpenConns(12)
			db.SetMaxIdleConns(4)
			db.SetConnMaxLifetime(5 * time.Minute)
			return db, nil
		}
		if db != nil {
			_ = db.Close()
		}
		log.Printf("database not ready (%d/30): %v", i+1, err)
		time.Sleep(time.Second)
	}
	return nil, fmt.Errorf("connect to MySQL: %w", err)
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS User (
		id BIGINT NOT NULL AUTO_INCREMENT, name VARCHAR(255) NOT NULL UNIQUE,
		password VARCHAR(255) NOT NULL, registration_time TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	if err != nil {
		return err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS Measurment (
		timestamp TIMESTAMP NOT NULL PRIMARY KEY,
		altitude_raw VARBINARY(512), altitude VARBINARY(512),
		longitude_raw VARBINARY(512), longitude VARBINARY(512),
		latitude_raw VARBINARY(512), latitude VARBINARY(512),
		velocity_raw VARBINARY(512), velocity VARBINARY(512)
	) ENGINE=InnoDB`)
	return err
}

func (r *Repository) CreateUser(name, hash string) (sql.Result, error) {
	return r.db.Exec("INSERT INTO User (name,password,registration_time) VALUES (?,?,UTC_TIMESTAMP())", name, hash)
}

func (r *Repository) Credentials(name string) (int64, string, error) {
	var id int64
	var encoded string
	err := r.db.QueryRow("SELECT id,password FROM User WHERE name=?", name).Scan(&id, &encoded)
	return id, encoded, err
}

func (r *Repository) Username(id int64) (string, error) {
	var name string
	err := r.db.QueryRow("SELECT name FROM User WHERE id=?", id).Scan(&name)
	return name, err
}

func (r *Repository) Measurements(from, to time.Time) ([]Measurement, error) {
	rows, err := r.db.Query(`SELECT timestamp,altitude,longitude,latitude,velocity FROM Measurment WHERE timestamp>=? AND timestamp<=? ORDER BY timestamp`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Measurement, 0)
	for rows.Next() {
		var ts time.Time
		var al, lo, la, ve []byte
		if err := rows.Scan(&ts, &al, &lo, &la, &ve); err != nil {
			return nil, err
		}
		values := make([]float64, 4)
		for i, b := range [][]byte{al, lo, la, ve} {
			values[i], err = r.unseal(b)
			if err != nil {
				return nil, ErrDecrypt
			}
		}
		items = append(items, Measurement{ts.UTC(), values[0], values[1], values[2], values[3]})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

// SaveMeasurement заменяет пропуски средними значениями, сохраняя исходные поля отдельно.
func (r *Repository) SaveMeasurement(raw RawMeasurement) error {
	fields := []struct {
		name     string
		raw      *float64
		min, max float64
	}{
		{"altitude", raw.Altitude, 100, 1000},
		{"longitude", raw.Longitude, -180, 180},
		{"latitude", raw.Latitude, -90, 90},
		{"velocity", raw.Velocity, 0, 50000},
	}

	args := []any{time.Unix(raw.Timestamp, 0).UTC()}
	for _, field := range fields {
		var value float64
		var original any
		var err error
		if field.raw != nil && finite(*field.raw) {
			value = *field.raw
			original, err = r.seal(value)
			if err != nil {
				return err
			}
		} else {
			value, err = r.averageHistorical(field.name)
			if err != nil {
				return fmt.Errorf("missing %s and no history is available: %w", field.name, err)
			}
		}
		if value < field.min || value > field.max {
			return errors.New("ISS API response contained out-of-range measurements")
		}
		encrypted, err := r.seal(value)
		if err != nil {
			return err
		}
		args = append(args, original, encrypted)
	}

	_, err := r.db.Exec(`
		INSERT INTO Measurment (
			timestamp, altitude_raw, altitude, longitude_raw, longitude,
			latitude_raw, latitude, velocity_raw, velocity
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			altitude_raw=VALUES(altitude_raw), altitude=VALUES(altitude),
			longitude_raw=VALUES(longitude_raw), longitude=VALUES(longitude),
			latitude_raw=VALUES(latitude_raw), latitude=VALUES(latitude),
			velocity_raw=VALUES(velocity_raw), velocity=VALUES(velocity)`, args...)
	return err
}

func (r *Repository) averageHistorical(field string) (float64, error) {
	column := map[string]string{"altitude": "altitude", "longitude": "longitude", "latitude": "latitude", "velocity": "velocity"}[field]
	if column == "" {
		return 0, errors.New("unknown measurement field")
	}
	rows, err := r.db.Query("SELECT " + column + " FROM Measurment WHERE " + column + " IS NOT NULL ORDER BY timestamp DESC LIMIT 20")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var total float64
	var count int
	for rows.Next() {
		var encrypted []byte
		if err := rows.Scan(&encrypted); err != nil {
			return 0, err
		}
		v, err := r.unseal(encrypted)
		if err != nil {
			return 0, err
		}
		total += v
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if count == 0 {
		return 0, errors.New("no previous measurements")
	}
	return total / float64(count), nil
}

func (r *Repository) seal(v float64) ([]byte, error) {
	plain := []byte(strconv.FormatFloat(v, 'f', 6, 64))
	nonce := make([]byte, r.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return r.aead.Seal(nonce, nonce, plain, nil), nil
}

func (r *Repository) unseal(v []byte) (float64, error) {
	n := r.aead.NonceSize()
	if len(v) < n {
		return 0, errors.New("invalid encrypted measurement")
	}
	b, err := r.aead.Open(nil, v[:n], v[n:], nil)
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(string(b), 64)
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
