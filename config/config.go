package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

// Config holds runtime environment variables for the application.
type Config struct {
	AppPort        string
	AppEnv         string
	DBHost         string
	DBPort         string
	DBUser         string
	DBPassword     string
	DBName         string
	JWTSecret      string
	PresensiAPIKey string
}

// AppConfig is the globally accessible configuration instance.
var AppConfig *Config

// LoadConfig reads configuration values from the .env file or system environment variables.
func LoadConfig() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("Notice: .env file not found, falling back to system environment variables.")
	}

	cfg := &Config{
		AppPort:        getEnv("APP_PORT", "3000"),
		AppEnv:     getEnv("APP_ENV", "development"),
		DBHost:     getEnv("DB_HOST", "127.0.0.1"),
		DBPort:     getEnv("DB_PORT", "3306"),
		DBUser:     getEnv("DB_USER", "digitalpiket"),
		DBPassword: getEnv("DB_PASSWORD", "piketsmkpenus#"),
		DBName:     getEnv("DB_NAME", "digitalpiket"),
		JWTSecret:  getEnv("JWT_SECRET", "epiket_smkpluspenus_super_secret_jwt_2026"),
		PresensiAPIKey: getEnv("PRESENSI_API_KEY", "penus2026secret"),
	}

	AppConfig = cfg
	return cfg
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists && value != "" {
		return value
	}
	return fallback
}
