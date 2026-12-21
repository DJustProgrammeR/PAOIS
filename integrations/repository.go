package integrations

import (
	"PAOIS/internal/domain/models"
	"database/sql"
	"errors"
	"time"
)

type Repository struct{ db *sql.DB }

var ErrUserID = errors.New("could not retrieve inserted user ID")

func (r *Repository) CreateUser(user models.User) (int64, error) {
	res, err := r.db.Exec("INSERT INTO User (name,password,registration_time) VALUES (?,?,UTC_TIMESTAMP())", user.Name, user.PasswordHash)
	if err != nil {
		return 0, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return 0, ErrUserID
	}

	return id, nil
}

func (r *Repository) Credentials(name string) (models.User, error) {
	user := models.User{Name: name}
	err := r.db.QueryRow("SELECT id,password FROM User WHERE name=?", name).Scan(&user.ID, &user.PasswordHash)

	return user, err
}

func (r *Repository) Username(id int64) (string, error) {
	var name string

	err := r.db.QueryRow("SELECT name FROM User WHERE id=?", id).Scan(&name)

	return name, err
}

func (r *Repository) Measurements(from, to time.Time) ([]models.EncryptedMeasurement, error) {
	rows, err := r.db.Query(`SELECT timestamp,altitude,longitude,latitude,velocity FROM Measurment WHERE timestamp>=? AND timestamp<=? ORDER BY timestamp`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]models.EncryptedMeasurement, 0)

	for rows.Next() {
		var item models.EncryptedMeasurement

		v := &item.Values
		if err := rows.Scan(&item.Timestamp, &v[models.Altitude], &v[models.Longitude], &v[models.Latitude], &v[models.Velocity]); err != nil {
			return nil, err
		}

		items = append(items, item)
	}

	return items, rows.Err()
}

func (r *Repository) SaveMeasurement(item models.EncryptedMeasurement) error {
	raw, v := item.Raw, item.Values
	_, err := r.db.Exec(`
		INSERT INTO Measurment (
			timestamp, altitude_raw, altitude, longitude_raw, longitude,
			latitude_raw, latitude, velocity_raw, velocity
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			altitude_raw=VALUES(altitude_raw), altitude=VALUES(altitude),
			longitude_raw=VALUES(longitude_raw), longitude=VALUES(longitude),
			latitude_raw=VALUES(latitude_raw), latitude=VALUES(latitude),
			velocity_raw=VALUES(velocity_raw), velocity=VALUES(velocity)`, item.Timestamp,
		raw[models.Altitude], v[models.Altitude],
		raw[models.Longitude], v[models.Longitude],
		raw[models.Latitude], v[models.Latitude],
		raw[models.Velocity], v[models.Velocity])

	return err
}

func (r *Repository) RecentValues(field models.Field, limit int) ([][]byte, error) {
	column := map[models.Field]string{models.Altitude: "altitude", models.Longitude: "longitude", models.Latitude: "latitude", models.Velocity: "velocity"}[field]
	if column == "" {
		return nil, errors.New("unknown measurement field")
	}

	rows, err := r.db.Query("SELECT "+column+" FROM Measurment WHERE "+column+" IS NOT NULL ORDER BY timestamp DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var values [][]byte

	for rows.Next() {
		var value []byte

		if err := rows.Scan(&value); err != nil {
			return nil, err
		}

		values = append(values, value)
	}

	return values, rows.Err()
}
