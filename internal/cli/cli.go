package cli

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/chzyer/readline"
	"github.com/gopal/go-auth-system/internal/auth"
	"github.com/gopal/go-auth-system/internal/database"
	"github.com/gopal/go-auth-system/internal/mfa"
	"github.com/gopal/go-auth-system/internal/session"
)

// AppState holds the current logged-in state
type AppState struct {
	LoggedIn     bool
	CurrentUser  *database.User
	SessionToken string
}

var state = &AppState{}

// Run starts the interactive CLI loop
func Run() {
	printBanner()

	// Configure readline with tab-completion
	rl, err := readline.NewEx(&readline.Config{
		Prompt:          buildPrompt(),
		HistoryFile:     "/tmp/go-auth-history",
		AutoComplete:    buildCompleter(),
		InterruptPrompt: "^C",
		EOFPrompt:       "exit",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error starting CLI:", err)
		os.Exit(1)
	}
	defer rl.Close()

	for {
		// Refresh prompt based on login state
		rl.SetPrompt(buildPrompt())

		line, err := rl.Readline()
		if err != nil {
			// EOF or Ctrl+C
			fmt.Println("\nGoodbye!")
			return
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Check session validity on every command when logged in
		if state.LoggedIn {
			if expired := checkSessionExpiry(); expired {
				continue
			}
		}

		handleCommand(line)
	}
}

// handleCommand routes input to the correct handler
func handleCommand(input string) {
	parts := strings.Fields(input)
	cmd := strings.ToLower(parts[0])

	if state.LoggedIn {
		handleAuthenticatedCommand(cmd)
	} else {
		handleUnauthenticatedCommand(cmd)
	}
}

// handleUnauthenticatedCommand handles commands before login
func handleUnauthenticatedCommand(cmd string) {
	switch cmd {
	case "register":
		cmdRegister()
	case "login":
		cmdLogin()
	case "help":
		printHelpUnauthenticated()
	case "exit", "quit":
		fmt.Println("Goodbye!")
		os.Exit(0)
	default:
		printError("Unknown command: '" + cmd + "'. Type 'help' for available commands.")
	}
}

// handleAuthenticatedCommand handles commands after login
func handleAuthenticatedCommand(cmd string) {
	switch cmd {
	case "whoami":
		cmdWhoami()
	case "enable-2fa":
		cmdEnable2FA()
	case "disable-2fa":
		cmdDisable2FA()
	case "logout":
		cmdLogout()
	case "help":
		printHelpAuthenticated()
	case "exit", "quit":
		cmdLogout()
		fmt.Println("Goodbye!")
		os.Exit(0)
	default:
		printError("Unknown command: '" + cmd + "'. Type 'help' for available commands.")
	}
}

// Commands

func cmdRegister() {
	fmt.Println()
	printInfo("=== Register New Account ===")

	username := promptInput("Username: ")
	if username == "" {
		printError("Username cannot be empty.")
		return
	}

	password := promptPassword("Password: ")
	if password == "" {
		printError("Password cannot be empty.")
		return
	}

	confirm := promptPassword("Confirm Password: ")
	if password != confirm {
		printError("Passwords do not match.")
		return
	}

	if len(password) < 6 {
		printError("Password must be at least 6 characters.")
		return
	}

	if err := auth.Register(username, password); err != nil {
		printError("Registration failed: " + err.Error())
		return
	}

	printSuccess("Account created successfully! You can now login.")
	fmt.Println()
}

func cmdLogin() {
	fmt.Println()
	printInfo("=== Login ===")

	username := promptInput("Username: ")
	if username == "" {
		printError("Username cannot be empty.")
		return
	}

	password := promptPassword("Password: ")
	if password == "" {
		printError("Password cannot be empty.")
		return
	}

	user, err := auth.Authenticate(username, password)
	if err != nil {
		printError("Login failed: " + err.Error())
		return
	}

	// If 2FA is enabled, prompt for OTP
	if user.MFAEnabled {
		code := promptInput("Authenticator Code (6 digits): ")
		if !mfa.Verify(user.MFASecret, code) {
			printError("Invalid authenticator code.")
			return
		}
	}

	// Create session
	sess, err := session.Create(user.ID)
	if err != nil {
		printError("Failed to create session: " + err.Error())
		return
	}

	// Update app state
	state.LoggedIn = true
	state.CurrentUser = user
	state.SessionToken = sess.Token

	printSuccess("Login successful! Welcome, " + user.Username + "!")
	fmt.Println()

	// Auto-display user info after login
	printUserInfo(user, sess)
}

func cmdWhoami() {
	// Refresh user from DB to get latest MFA status etc.
	user, err := auth.GetUserByID(state.CurrentUser.ID)
	if err != nil {
		printError("Could not fetch user details: " + err.Error())
		return
	}
	state.CurrentUser = user

	sess, err := session.Validate(state.SessionToken)
	if err != nil {
		printError(err.Error())
		state.LoggedIn = false
		return
	}

	fmt.Println()
	printInfo("=== Current User ===")
	printUserInfo(user, sess)
}

func cmdEnable2FA() {
	// Refresh to get latest state
	user, err := auth.GetUserByID(state.CurrentUser.ID)
	if err != nil {
		printError("Could not fetch user details: " + err.Error())
		return
	}

	if user.MFAEnabled {
		printWarning("2FA is already enabled for your account.")
		return
	}

	fmt.Println()
	printInfo("=== Enable Two-Factor Authentication ===")
	printInfo("Setting up TOTP (Google Authenticator / Microsoft Authenticator)")
	fmt.Println()

	secret, otpURL, err := mfa.GenerateSecret(user.Username)
	if err != nil {
		printError("Failed to generate 2FA secret: " + err.Error())
		return
	}

	fmt.Println("Scan the QR code below with your authenticator app:")
	fmt.Println()

	// Print QR code to terminal
	if err := mfa.PrintQRCode(otpURL); err != nil {
		printWarning("Could not render QR code. Use the manual key below.")
	}

	fmt.Println()
	printInfo("── Or enter this key manually ──")
	fmt.Printf("  Secret Key: %s\n", bold(secret))
	fmt.Printf("  OTP URL:    %s\n", otpURL)
	fmt.Println()

	// Verify the user can actually generate a valid code
	printInfo("Enter the 6-digit code from your authenticator to confirm setup:")
	code := promptInput("Verification Code: ")

	if !mfa.Verify(secret, code) {
		printError("Invalid code. 2FA setup cancelled. Please try again.")
		return
	}

	if err := mfa.Enable(user.ID, secret); err != nil {
		printError("Failed to enable 2FA: " + err.Error())
		return
	}

	state.CurrentUser.MFAEnabled = true
	printSuccess("Two-factor authentication enabled successfully!")
	fmt.Println()
}

func cmdDisable2FA() {
	user, err := auth.GetUserByID(state.CurrentUser.ID)
	if err != nil {
		printError("Could not fetch user details: " + err.Error())
		return
	}

	if !user.MFAEnabled {
		printWarning("2FA is not enabled for your account.")
		return
	}

	fmt.Println()
	printInfo("=== Disable Two-Factor Authentication ===")

	// Require a valid OTP to disable (security measure)
	code := promptInput("Enter your current authenticator code to confirm: ")
	if !mfa.Verify(user.MFASecret, code) {
		printError("Invalid code. 2FA was NOT disabled.")
		return
	}

	if err := mfa.Disable(user.ID); err != nil {
		printError("Failed to disable 2FA: " + err.Error())
		return
	}

	state.CurrentUser.MFAEnabled = false
	printSuccess("Two-factor authentication disabled.")
	fmt.Println()
}

func cmdLogout() {
	if err := session.Delete(state.SessionToken); err != nil {
		printWarning("Could not delete session from database.")
	}

	username := state.CurrentUser.Username
	state.LoggedIn = false
	state.CurrentUser = nil
	state.SessionToken = ""

	printSuccess("Logged out successfully. Goodbye, " + username + "!")
	fmt.Println()
}

// Helpers

func checkSessionExpiry() bool {
	_, err := session.Validate(state.SessionToken)
	if err != nil {
		printError("Session expired. Please login again.")
		state.LoggedIn = false
		state.CurrentUser = nil
		state.SessionToken = ""
		return true
	}
	return false
}

func printUserInfo(user *database.User, sess *database.Session) {
	mfaStatus := colorRed("Disabled")
	if user.MFAEnabled {
		mfaStatus = colorGreen("Enabled")
	}

	lastLogin := "Never"
	if user.LastLogin != nil {
		lastLogin = user.LastLogin.Format("2006-01-02 15:04:05")
	}

	remaining := session.TimeRemaining(sess)

	fmt.Printf("  %-20s %s\n", "Username:", bold(user.Username))
	fmt.Printf("  %-20s %s\n", "Registered:", user.CreatedAt.Format("2006-01-02"))
	fmt.Printf("  %-20s %s\n", "MFA Status:", mfaStatus)
	fmt.Printf("  %-20s %s\n", "Session Expires In:", formatDuration(remaining))
	fmt.Printf("  %-20s %s\n", "Last Login:", lastLogin)
	fmt.Println()
}

func printHelpUnauthenticated() {
	fmt.Println()
	printInfo("Available Commands (not logged in):")
	fmt.Println("  register   — Create a new account")
	fmt.Println("  login      — Login with username and password")
	fmt.Println("  help       — Show this help message")
	fmt.Println("  exit       — Quit the program")
	fmt.Println()
}

func printHelpAuthenticated() {
	fmt.Println()
	printInfo("Available Commands (logged in):")
	fmt.Println("  whoami     — Show current user details")
	fmt.Println("  enable-2fa  — Enable TOTP two-factor authentication")
	fmt.Println("  disable-2fa — Disable two-factor authentication")
	fmt.Println("  logout     — End your session")
	fmt.Println("  help       — Show this help message")
	fmt.Println("  exit       — Logout and quit")
	fmt.Println()
}

func buildPrompt() string {
	if state.LoggedIn && state.CurrentUser != nil {
		return colorGreen("["+state.CurrentUser.Username+"]") + " $ "
	}
	return colorCyan("[go-auth]") + " $ "
}

func buildCompleter() readline.AutoCompleter {
	if state.LoggedIn {
		return readline.NewPrefixCompleter(
			readline.PcItem("whoami"),
			readline.PcItem("enable-2fa"),
			readline.PcItem("disable-2fa"),
			readline.PcItem("logout"),
			readline.PcItem("help"),
			readline.PcItem("exit"),
		)
	}
	return readline.NewPrefixCompleter(
		readline.PcItem("register"),
		readline.PcItem("login"),
		readline.PcItem("help"),
		readline.PcItem("exit"),
	)
}

func printBanner() {
	fmt.Println(colorCyan(`
	Go CLI Authentication
	 Secure Login System v1.0
	 `))
	fmt.Println()
	fmt.Println("  Type 'help' to see available commands.")
	fmt.Println()
}

func formatDuration(d time.Duration) string {
	if d <= 0 {
		return colorRed("Expired")
	}
	m := int(d.Minutes())
	s := int(d.Seconds()) % 60
	return fmt.Sprintf("%dm %ds", m, s)
}

//Input helper

func promptInput(prompt string) string {
	rl, _ := readline.New(prompt)
	defer rl.Close()
	line, _ := rl.Readline()
	return strings.TrimSpace(line)
}

func promptPassword(prompt string) string {
	rl, _ := readline.New(prompt)
	defer rl.Close()
	line, err := rl.ReadPassword(prompt)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(line))
}

//color/style helpers (ANSI)

func colorGreen(s string) string  { return "\033[32m" + s + "\033[0m" }
func colorRed(s string) string    { return "\033[31m" + s + "\033[0m" }
func colorCyan(s string) string   { return "\033[36m" + s + "\033[0m" }
func colorYellow(s string) string { return "\033[33m" + s + "\033[0m" }
func bold(s string) string        { return "\033[1m" + s + "\033[0m" }

func printSuccess(msg string) { fmt.Println(colorGreen("✓ " + msg)) }
func printError(msg string)   { fmt.Println(colorRed("✗ " + msg)) }
func printInfo(msg string)    { fmt.Println(colorCyan("ℹ " + msg)) }
func printWarning(msg string) { fmt.Println(colorYellow("⚠ " + msg)) }
