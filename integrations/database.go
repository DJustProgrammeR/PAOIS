package integrations

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

func OpenRepository(dsn string) (*Repository, error) {
	db, err := openDatabase(dsn)
	if err != nil {
		return nil, err
	}

	if err := migrate(db); err != nil {
		db.Close()

		return nil, err
	}

	return &Repository{db: db}, nil
}

func (r *Repository) Close() error { return r.db.Close() }

func openDatabase(dsn string) (*sql.DB, error) {
	var (
		db  *sql.DB
		err error
	)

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
