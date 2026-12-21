CREATE TABLE IF NOT EXISTS User (
    id BIGINT NOT NULL AUTO_INCREMENT,
    name VARCHAR(255) NOT NULL UNIQUE,
    password VARCHAR(255) NOT NULL,
    registration_time TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Значения измерений зашифрованы с помощью AES-GCM и хранятся вместе со случайным одноразовым значением (nonce).
-- Временные метки доступны для запросов, чтобы на панели можно было выбрать период.
CREATE TABLE IF NOT EXISTS Measurment (
    timestamp TIMESTAMP NOT NULL PRIMARY KEY,
    altitude_raw VARBINARY(512),
    altitude VARBINARY(512),
    longitude_raw VARBINARY(512),
    longitude VARBINARY(512),
    latitude_raw VARBINARY(512),
    latitude VARBINARY(512),
    velocity_raw VARBINARY(512),
    velocity VARBINARY(512)
) ENGINE=InnoDB;
