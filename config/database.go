package config

import (
	"crypto/rand"
	"fmt"
	"log"
	"math/big"
	"time"

	"e-piket-be/internal/models"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB holds the active GORM database connection instance.
var DB *gorm.DB

const tokenCharset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // Unambiguous uppercase alphanumeric charset

// GenerateRandomToken generates a cryptographically secure random alphanumeric string of specified length.
func GenerateRandomToken(length int) (string, error) {
	result := make([]byte, length)
	charsetLen := big.NewInt(int64(len(tokenCharset)))

	for i := 0; i < length; i++ {
		num, err := rand.Int(rand.Reader, charsetLen)
		if err != nil {
			return "", err
		}
		result[i] = tokenCharset[num.Int64()]
	}
	return string(result), nil
}

// GetOrCreateTodayToken retrieves the daily access token for today, or generates a new one if not yet present.
func GetOrCreateTodayToken(db *gorm.DB) (*models.DailyToken, error) {
	today := time.Now().Format("2006-01-02")

	var dailyToken models.DailyToken
	err := db.Where("tanggal = ?", today).First(&dailyToken).Error
	if err == nil {
		return &dailyToken, nil
	}

	if err != gorm.ErrRecordNotFound {
		return nil, err
	}

	newTokenStr, err := GenerateRandomToken(4)
	if err != nil {
		return nil, err
	}

	dailyToken = models.DailyToken{
		Tanggal: today,
		Token:   newTokenStr,
	}

	if err := db.Create(&dailyToken).Error; err != nil {
		return nil, err
	}

	return &dailyToken, nil
}

// ConnectDB establishes a connection pool to MySQL and executes schema migrations.
func ConnectDB(cfg *Config) *gorm.DB {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.DBUser,
		cfg.DBPassword,
		cfg.DBHost,
		cfg.DBPort,
		cfg.DBName,
	)

	gormLogLevel := logger.Info
	if cfg.AppEnv == "production" {
		gormLogLevel = logger.Error
	}

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(gormLogLevel),
	})
	if err != nil {
		log.Fatalf("Database connection failure: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("Failed to retrieve generic database object: %v", err)
	}

	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Hour)

	log.Println("MySQL database connection established.")

	// Execute automated schema migrations
	err = db.AutoMigrate(
		&models.User{},
		&models.DailyToken{},
		&models.JamKosong{},
		&models.StudentAbsence{},
	)
	if err != nil {
		log.Printf("Schema migration warning: %v", err)
	} else {
		log.Println("Database schema migrations verified.")
	}

	// Seed default administrator account if table is empty
	seedDefaultUser(db)

	// Ensure today's token is initialized on server startup
	if tokenData, err := GetOrCreateTodayToken(db); err == nil {
		log.Printf("🔑 Today's Access Token (%s): %s", tokenData.Tanggal, tokenData.Token)
	}

	DB = db
	return db
}

func seedDefaultUser(db *gorm.DB) {
	defaultEmail := "smkpluspenus@gmail.com"
	var user models.User
	if err := db.Where("email = ?", defaultEmail).First(&user).Error; err == gorm.ErrRecordNotFound {
		newUser := models.User{
			Name:  "Guru Piket SMK Plus Pelita Nusantara",
			Email: defaultEmail,
			Role:  "guru_piket",
		}
		if err := db.Create(&newUser).Error; err != nil {
			log.Printf("Failed to seed default account: %v", err)
		} else {
			log.Printf("Default account seeded: %s", defaultEmail)
		}
	}
}
