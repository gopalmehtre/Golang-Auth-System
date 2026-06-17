package session

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/gopal/go-auth-system/internal/database"
	"gorm.io/gorm"
)

const SessionDuration = 15 * time.Minute

// ErrSessionExpired is returned when the session has timed out
var ErrSessionExpired = errors.New("session expired, please login again")

// ErrSessionNotFound is returned when no session record exists
var ErrSessionNotFound = errors.New("session not found")

// Create generates a new session token for the given user and persists it
func Create(userID uint) (*database.Session, error) {
	// Generate a cryptographically secure random token
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokenBytes)

	sess := database.Session{
		UserID:    userID,
		Token:     token,
		ExpiresAt: time.Now().Add(SessionDuration),
	}

	if err := database.DB.Create(&sess).Error; err != nil {
		return nil, err
	}

	return &sess, nil
}

// Validate checks if a token is valid and not expired, then returns the session
func Validate(token string) (*database.Session, error) {
	var sess database.Session
	result := database.DB.Where("token = ?", token).First(&sess)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, ErrSessionNotFound
	}
	if result.Error != nil {
		return nil, result.Error
	}

	if time.Now().After(sess.ExpiresAt) {
		// Clean up expired session
		database.DB.Delete(&sess)
		return nil, ErrSessionExpired
	}

	return &sess, nil
}

// Refresh extends an existing session's expiry
func Refresh(token string) error {
	return database.DB.Model(&database.Session{}).
		Where("token = ?", token).
		Update("expires_at", time.Now().Add(SessionDuration)).Error
}

// Delete removes a session (logout)
func Delete(token string) error {
	return database.DB.Where("token = ?", token).Delete(&database.Session{}).Error
}

// DeleteAllForUser removes all sessions for a given user
func DeleteAllForUser(userID uint) error {
	return database.DB.Where("user_id = ?", userID).Delete(&database.Session{}).Error
}

// TimeRemaining returns how long until the session expires
func TimeRemaining(sess *database.Session) time.Duration {
	return time.Until(sess.ExpiresAt).Round(time.Second)
}
