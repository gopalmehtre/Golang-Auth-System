package database

import (
	"log"
	"os"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// User represents the users table
type User struct {
	ID             uint      `gorm:"primaryKey;autoIncrement"`
	Username       string    `gorm:"uniqueIndex;not null"`
	PasswordHash   string    `gorm:"not null"`
	MFAEnabled     bool      `gorm:"default:false"`
	MFASecret      string    `gorm:"default:''"`
	FailedAttempts int       `gorm:"default:0"`
	LockedUntil    *time.Time
	CreatedAt      time.Time
	LastLogin      *time.Time
}

// Session represents the sessions table
type Session struct {
	ID        uint      `gorm:"primaryKey;autoIncrement"`
	UserID    uint      `gorm:"not null;index"`
	Token     string    `gorm:"uniqueIndex;not null"`
	ExpiresAt time.Time `gorm:"not null"`
	CreatedAt time.Time
}

var DB *gorm.DB

// Init connects to SQLite and runs auto-migrations
func Init(dsn string) error {
	// Suppress GORM query logs in normal use
	newLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		logger.Config{
			SlowThreshold:             time.Second,
			LogLevel:                  logger.Silent,
			IgnoreRecordNotFoundError: true,
			Colorful:                  false,
		},
	)

	var err error
	DB, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: newLogger,
	})
	if err != nil {
		return err
	}

	// Auto-migrate creates/updates tables from struct definitions
	return DB.AutoMigrate(&User{}, &Session{})
}
