package auth

import (
	"errors"
	"time"

	"github.com/gopal/go-auth-system/internal/database"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const (
	MaxFailedAttempts = 5
	LockoutDuration   = 15 * time.Minute
	BcryptCost        = 12
)

// ErrUserNotFound is returned when the username doesn't exist
var ErrUserNotFound = errors.New("user not found")

// ErrInvalidPassword is returned when the password is wrong
var ErrInvalidPassword = errors.New("invalid password")

// ErrAccountLocked is returned when the account is locked
var ErrAccountLocked = errors.New("account is locked due to too many failed attempts")

// ErrUserExists is returned when the username is already taken
var ErrUserExists = errors.New("username already exists")

// Register creates a new user with a hashed password
func Register(username, password string) error {
	// Check if username already taken
	var existing database.User
	result := database.DB.Where("username = ?", username).First(&existing)
	if result.Error == nil {
		return ErrUserExists
	}
	if !errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return result.Error
	}

	// Hash the password with bcrypt
	hash, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	if err != nil {
		return err
	}

	user := database.User{
		Username:     username,
		PasswordHash: string(hash),
	}

	return database.DB.Create(&user).Error
}

// Authenticate checks credentials and returns the user on success.
// It handles failed-attempt tracking and lockout logic.
func Authenticate(username, password string) (*database.User, error) {
	var user database.User
	result := database.DB.Where("username = ?", username).First(&user)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if result.Error != nil {
		return nil, result.Error
	}

	// Check if account is locked
	if user.LockedUntil != nil && time.Now().Before(*user.LockedUntil) {
		remaining := time.Until(*user.LockedUntil).Round(time.Second)
		return nil, errors.New("account locked. Try again in " + remaining.String())
	}

	// Reset lockout if lock has expired
	if user.LockedUntil != nil && time.Now().After(*user.LockedUntil) {
		database.DB.Model(&user).Updates(map[string]interface{}{
			"failed_attempts": 0,
			"locked_until":    nil,
		})
		user.FailedAttempts = 0
		user.LockedUntil = nil
	}

	// Verify password
	err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password))
	if err != nil {
		// Increment failed attempts
		user.FailedAttempts++
		updates := map[string]interface{}{
			"failed_attempts": user.FailedAttempts,
		}

		if user.FailedAttempts >= MaxFailedAttempts {
			lockUntil := time.Now().Add(LockoutDuration)
			updates["locked_until"] = lockUntil
			database.DB.Model(&user).Updates(updates)
			return nil, errors.New("too many failed attempts. Account locked for 15 minutes")
		}

		database.DB.Model(&user).Updates(updates)
		remaining := MaxFailedAttempts - user.FailedAttempts
		return nil, errors.New("invalid password. " + itoa(remaining) + " attempt(s) remaining before lockout")
	}

	// Successful login — reset failed attempts and update last login
	now := time.Now()
	database.DB.Model(&user).Updates(map[string]interface{}{
		"failed_attempts": 0,
		"locked_until":    nil,
		"last_login":      now,
	})
	user.FailedAttempts = 0
	user.LockedUntil = nil
	user.LastLogin = &now

	return &user, nil
}

// GetUserByID fetches a fresh copy of the user from the database
func GetUserByID(id uint) (*database.User, error) {
	var user database.User
	if err := database.DB.First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// UpdateLastLogin updates the last login timestamp for a user
func UpdateLastLogin(userID uint) {
	now := time.Now()
	database.DB.Model(&database.User{}).Where("id = ?", userID).Update("last_login", now)
}

// itoa converts int to string without importing strconv at package level
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	result := ""
	for n > 0 {
		result = string(rune('0'+n%10)) + result
		n /= 10
	}
	return result
}
