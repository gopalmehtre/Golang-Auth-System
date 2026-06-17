package auth_test

import (
	"strings"
	"testing"

	"github.com/gopal/go-auth-system/internal/auth"
	"github.com/gopal/go-auth-system/internal/database"
)

func setupTestDB(t *testing.T) {
	t.Helper()
	if err := database.Init(":memory:"); err != nil {
		t.Fatalf("failed to init test DB: %v", err)
	}
}

func TestRegister_Success(t *testing.T) {
	setupTestDB(t)
	err := auth.Register("testuser", "password123")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestRegister_DuplicateUsername(t *testing.T) {
	setupTestDB(t)
	_ = auth.Register("dupuser", "password123")
	err := auth.Register("dupuser", "anotherpass")
	if err == nil {
		t.Fatal("expected error for duplicate username, got nil")
	}
	if err != auth.ErrUserExists {
		t.Fatalf("expected ErrUserExists, got: %v", err)
	}
}

func TestAuthenticate_Success(t *testing.T) {
	setupTestDB(t)
	_ = auth.Register("loginuser", "correctpass")

	user, err := auth.Authenticate("loginuser", "correctpass")
	if err != nil {
		t.Fatalf("expected successful login, got: %v", err)
	}
	if user.Username != "loginuser" {
		t.Fatalf("expected username 'loginuser', got '%s'", user.Username)
	}
}

func TestAuthenticate_WrongPassword(t *testing.T) {
	setupTestDB(t)
	_ = auth.Register("passuser", "rightpass")

	_, err := auth.Authenticate("passuser", "wrongpass")
	if err == nil {
		t.Fatal("expected error for wrong password, got nil")
	}
}

func TestAuthenticate_UserNotFound(t *testing.T) {
	setupTestDB(t)

	_, err := auth.Authenticate("nobody", "pass")
	if err != auth.ErrUserNotFound {
		t.Fatalf("expected ErrUserNotFound, got: %v", err)
	}
}

func TestAuthenticate_AccountLockout(t *testing.T) {
	setupTestDB(t)
	_ = auth.Register("lockuser", "correctpass")

	// Exhaust failed attempts
	for i := 0; i < auth.MaxFailedAttempts; i++ {
		auth.Authenticate("lockuser", "wrongpass") //nolint
	}

	_, err := auth.Authenticate("lockuser", "correctpass")
	if err == nil {
		t.Fatal("expected account lockout error, got nil")
	}
	if !strings.Contains(err.Error(), "locked") {
		t.Fatalf("expected lockout message, got: %v", err)
	}
}
