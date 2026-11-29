package config

import (
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv string
	Port   string

	// MinIO / S3
	S3Endpoint  string
	S3AccessKey string
	S3SecretKey string
	S3UseSSL    bool

	// MongoDB
	MongoURI      string
	MongoDatabase string

	// ClickHouse
	ClickHouseAddr     string
	ClickHouseDatabase string
	ClickHouseUsername string
	ClickHousePassword string

	// Auth / JWT
	JWTSecret string
	JWTTTL    time.Duration

	// Worker Pool
	WorkerConcurrency int
	LogLockStaleAfter time.Duration
}

func LoadConfig() *Config {
	_ = godotenv.Load()

	return &Config{
		AppEnv: getEnv("APP_ENV", "development"),
		Port:   getEnv("APP_PORT", "8080"),

		S3Endpoint:  getEnv("S3_ENDPOINT", "localhost:9000"),
		S3AccessKey: getEnv("S3_ACCESS_KEY", "minioadmin"),
		S3SecretKey: getEnv("S3_SECRET_KEY", "minioadmin"),
		S3UseSSL:    getBoolEnv("S3_USE_SSL", false),

		MongoURI:      getEnv("MONGO_URI", "mongodb://localhost:27017"),
		MongoDatabase: getEnv("MONGO_DATABASE", "rtc_analyzer"),

		ClickHouseAddr:     getEnv("CLICKHOUSE_ADDR", "localhost:9002"),
		ClickHouseDatabase: getEnv("CLICKHOUSE_DATABASE", "rtc_analytics"),
		ClickHouseUsername: getEnv("CLICKHOUSE_USERNAME", "default"),
		ClickHousePassword: getEnv("CLICKHOUSE_PASSWORD", ""),

		JWTSecret: getEnv("JWT_SECRET", "dev-change-this-secret-in-production"),
		JWTTTL:    time.Duration(getIntEnv("JWT_TTL_HOURS", 24)) * time.Hour,

		WorkerConcurrency: getIntEnv("WORKER_CONCURRENCY", 5),
		LogLockStaleAfter: time.Duration(getIntEnv("LOG_LOCK_STALE_MINUTES", 5)) * time.Minute,
	}
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func getBoolEnv(key string, defaultVal bool) bool {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	parsed, err := strconv.ParseBool(val)
	if err != nil {
		return defaultVal
	}
	return parsed
}

func getIntEnv(key string, defaultVal int) int {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	parsed, err := strconv.Atoi(val)
	if err != nil {
		return defaultVal
	}
	return parsed
}
