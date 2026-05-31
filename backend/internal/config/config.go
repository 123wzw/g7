package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	InfluxDBURL    string
	InfluxDBToken  string
	InfluxDBOrg    string
	InfluxDBBucket string
	HTTPPort       string
	WebSocketAddr  string
	SampleInterval time.Duration
	AggregateInterval time.Duration
	RetentionPeriod time.Duration
	MaxConnections int
}

func Load() *Config {
	return &Config{
		InfluxDBURL:      getEnv("INFLUXDB_URL", "http://localhost:8086"),
		InfluxDBToken:    getEnv("INFLUXDB_TOKEN", "my-secret-token"),
		InfluxDBOrg:      getEnv("INFLUXDB_ORG", "profiler"),
		InfluxDBBucket:   getEnv("INFLUXDB_BUCKET", "profiler_data"),
		HTTPPort:         getEnv("HTTP_PORT", "8080"),
		WebSocketAddr:    getEnv("WS_ADDR", ":8080"),
		SampleInterval:   getEnvDuration("SAMPLE_INTERVAL", 10*time.Millisecond),
		AggregateInterval: getEnvDuration("AGGREGATE_INTERVAL", time.Second),
		RetentionPeriod:  getEnvDuration("RETENTION_PERIOD", 24*time.Hour),
		MaxConnections:   getEnvInt("MAX_CONNECTIONS", 100),
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value, exists := os.LookupEnv(key); exists {
		if d, err := time.ParseDuration(value); err == nil {
			return d
		}
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value, exists := os.LookupEnv(key); exists {
		if i, err := strconv.Atoi(value); err == nil {
			return i
		}
	}
	return defaultValue
}
