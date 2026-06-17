package mfa

import (
	"fmt"

	"github.com/gopal/go-auth-system/internal/database"
	"github.com/pquerna/otp/totp"
	"github.com/skip2/go-qrcode"
)

// GenerateSecret creates a new TOTP secret for the user and returns the
// OTP auth URL and a base64 QR code PNG.
func GenerateSecret(username string) (secret, otpAuthURL string, err error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "GoAuthSystem",
		AccountName: username,
	})
	if err != nil {
		return "", "", err
	}

	return key.Secret(), key.URL(), nil
}

// PrintQRCode prints the QR code to the terminal as ASCII art and also
// returns the manual entry secret for users who can't scan.
func PrintQRCode(otpAuthURL string) error {
	qr, err := qrcode.New(otpAuthURL, qrcode.Medium)
	if err != nil {
		return err
	}
	// Print compact QR using half-block Unicode chars (two rows per line)
	// This is roughly half the size of ToString() and is scannable by phone cameras
	fmt.Println(qr.ToSmallString(false))
	return nil
}

// Verify checks if a TOTP code is valid for the given secret
func Verify(secret, code string) bool {
	return totp.Validate(code, secret)
}

// Enable persists the TOTP secret and flips mfa_enabled = true
func Enable(userID uint, secret string) error {
	return database.DB.Model(&database.User{}).
		Where("id = ?", userID).
		Updates(map[string]interface{}{
			"mfa_enabled": true,
			"mfa_secret":  secret,
		}).Error
}

// Disable clears the secret and flips mfa_enabled = false
func Disable(userID uint) error {
	return database.DB.Model(&database.User{}).
		Where("id = ?", userID).
		Updates(map[string]interface{}{
			"mfa_enabled": false,
			"mfa_secret":  "",
		}).Error
}
