package session_test

import (
	"testing"
	"time"

	"github.com/gopal/go-auth-system/internal/database"
	"github.com/gopal/go-auth-system/internal/session"
)

func setupTestDB(t *testing.T) {
	t.Helper()
	if err := database.Init(":memory:"); err != nil {
		t.Fatalf("failed to init test DB: %v", err)
	}
	// Insert a dummy user
	database.DB.Create(&database.User{
		Username:     "sessionuser",
		PasswordHash: "hash",
	})
}

func TestCreate_And_Validate(t *testing.T) {
	setupTestDB(t)

	var user database.User
	database.DB.First(&user)

	sess, err := session.Create(user.ID)
	if err != nil {
		t.Fatalf("failed to create session: %v", err)
	}
	if sess.Token == "" {
		t.Fatal("expected non-empty session token")
	}

	validated, err := session.Validate(sess.Token)
	if err != nil {
		t.Fatalf("expected valid session, got: %v", err)
	}
	if validated.UserID != user.ID {
		t.Fatalf("session user ID mismatch: got %d, want %d", validated.UserID, user.ID)
	}
}

func TestValidate_ExpiredSession(t *testing.T) {
	setupTestDB(t)

	var user database.User
	database.DB.First(&user)

	sess, _ := session.Create(user.ID)

	// Force the session to be in the past
	pastTime := time.Now().Add(-1 * time.Hour)
	database.DB.Model(&database.Session{}).Where("token = ?", sess.Token).Update("expires_at", pastTime)

	_, err := session.Validate(sess.Token)
	if err != session.ErrSessionExpired {
		t.Fatalf("expected ErrSessionExpired, got: %v", err)
	}
}

func TestDelete_Session(t *testing.T) {
	setupTestDB(t)

	var user database.User
	database.DB.First(&user)

	sess, _ := session.Create(user.ID)
	if err := session.Delete(sess.Token); err != nil {
		t.Fatalf("failed to delete session: %v", err)
	}

	_, err := session.Validate(sess.Token)
	if err != session.ErrSessionNotFound {
		t.Fatalf("expected ErrSessionNotFound after delete, got: %v", err)
	}
}
