# Go CLI Authentication System

A secure, containerised command-line authentication system built in Go, featuring TOTP 2FA, session management, account lockout, and SQLite persistence — all accessible through an interactive terminal UI.

---

## Features

| Feature | Detail |
|---------|--------|
| Registration | bcrypt-hashed passwords (cost 12) |
| Login | Username + password, optional TOTP |
| 2FA | TOTP-compatible with Google / Microsoft Authenticator |
| Account lockout | Locked after 5 failed attempts for 15 minutes |
| Session management | 15-minute expiry, refreshed on activity |
| Interactive CLI | Tab-completion, command history, coloured output |
| Persistence | SQLite via GORM, volume-mounted in Docker |

---

## Quick Start (Docker — recommended)

### Prerequisites
- [Docker](https://docs.docker.com/get-docker/)
- [Docker Compose](https://docs.docker.com/compose/install/)

### Run

```bash
git clone https://github.com/YOUR_USERNAME/go-auth-system
cd go-auth-system

# Build the image
docker compose build

# Start the interactive CLI
docker compose run -it --rm app
```

> **Why `run -it` instead of `up`?**  
> This is an interactive CLI application. The `-i` flag keeps stdin open and `-t` allocates a pseudo-TTY so the `readline` prompt renders correctly. Using `docker compose up` without these flags will cause a nil-pointer panic in the readline library.

> **Note:** The SQLite database is stored in the `auth_data` Docker volume and persists across container restarts.

---

## Local Development (without Docker)

### Prerequisites
- Go 1.21+
- GCC (required by `go-sqlite3` CGo bindings)
  - **macOS:** `xcode-select --install`
  - **Ubuntu/Debian:** `sudo apt install gcc`
  - **Windows:** Install [TDM-GCC](https://jmeubank.github.io/tdm-gcc/) and ensure it is on your `PATH`

### Build & Run

```bash
# Download dependencies (uses vendor/ directory)
go mod download

# Linux / macOS
CGO_ENABLED=1 go run ./cmd/main.go

# Windows (PowerShell)
$env:CGO_ENABLED=1; go run ./cmd/main.go
```

The database is created at the path defined by `DB_PATH` (default: `/data/auth.db`). On Windows local runs, set `DB_PATH=./auth.db`.

### Run Tests

```bash
# Linux / macOS
CGO_ENABLED=1 go test ./...

# Windows (PowerShell)
$env:CGO_ENABLED=1; go test ./...
```

---

## Usage

### Before Login

```
[go-auth] $ register
[go-auth] $ login
[go-auth] $ help
[go-auth] $ exit
```

### After Login

```
[username] $ whoami
[username] $ enable-2fa
[username] $ disable-2fa
[username] $ logout
[username] $ help
[username] $ exit
```

### Walkthrough

#### 1. Register an Account

```
[go-auth] $ register

ℹ === Register New Account ===
Username: gopal
Password: ••••••••
Confirm Password: ••••••••
✓ Account created successfully! You can now login.
```

#### 2. Login

```
[go-auth] $ login

ℹ === Login ===
Username: gopal
Password: ••••••••
✓ Login successful! Welcome, gopal!

  Username:             gopal
  Registered:           2026-06-17
  MFA Status:           Disabled
  Session Expires In:   14m 59s
  Last Login:           Never
```

#### 3. Enable 2FA

```
[gopal] $ enable-2fa

ℹ === Enable Two-Factor Authentication ===
[QR code rendered in terminal]

  Secret Key: JBSWY3DPEHPK3PXP
  OTP URL:    otpauth://totp/GoAuthSystem:gopal?...

Verification Code: 123456
✓ Two-factor authentication enabled successfully!
```

#### 4. Login with 2FA

```
[go-auth] $ login
Username: gopal
Password: ••••••••
Authenticator Code (6 digits): 123456
✓ Login successful!
```

#### 5. Account Lockout

```
[go-auth] $ login
Username: gopal
Password: wrongpassword
✗ Login failed: invalid password. 4 attempt(s) remaining before lockout

# After 5 failures:
✗ Login failed: too many failed attempts. Account locked for 15 minutes
```

---

## Project Structure

```
go-auth-system/
├── cmd/
│   └── main.go                 # Entry point — DB init, start CLI
│
├── internal/
│   ├── auth/
│   │   ├── auth.go             # Register, Authenticate, lockout logic
│   │   └── auth_test.go        # Unit tests
│   ├── database/
│   │   └── database.go         # GORM models (User, Session) + DB init
│   ├── session/
│   │   ├── session.go          # Create, Validate, Delete sessions
│   │   └── session_test.go     # Unit tests
│   ├── mfa/
│   │   └── mfa.go              # TOTP generation + verification
│   └── cli/
│       └── cli.go              # Interactive CLI, all command handlers
│
├── migrations/
│   └── 001_init.sql            # Reference schema (GORM auto-migrates)
│
├── vendor/                     # Vendored dependencies (committed intentionally)
│   ├── github.com/
│   ├── golang.org/
│   └── gorm.io/
│
├── Dockerfile                  # Multi-stage build (builder + alpine runtime)
├── docker-compose.yml          # App service with stdin_open + tty for interactive use
├── go.mod
├── go.sum
└── README.md
```

---

## Dependency Management

This project uses **Go's vendor mode** — all third-party dependencies are copied into the `vendor/` directory and committed to the repository.

### Why vendor/ is committed

| Reason | Detail |
|--------|--------|
| **Offline Docker builds** | The `Dockerfile` builds with `-mod=vendor`, so `go build` never reaches the internet. This makes builds reproducible and fast, even in air-gapped CI/CD environments. |
| **No `go mod download` needed** | Anyone cloning the repo can build immediately without fetching dependencies. |
| **Tamper-proof builds** | The exact source code of every dependency is visible and auditable in the repo. No supply-chain surprises from a registry going down or a package being yanked. |

### Adding or updating a dependency

```bash
# Add a new dependency
go get github.com/some/package

# Re-vendor everything
go mod tidy
go mod vendor

# Commit the result
git add vendor/ go.mod go.sum
git commit -m "chore: add/update dependency"
```

---

## Database Schema

### `users`

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER | Primary key |
| `username` | TEXT | Unique |
| `password_hash` | TEXT | bcrypt (cost 12) |
| `mfa_enabled` | BOOLEAN | Default false |
| `mfa_secret` | TEXT | TOTP secret (empty if disabled) |
| `failed_attempts` | INTEGER | Reset on successful login |
| `locked_until` | DATETIME | NULL if not locked |
| `created_at` | DATETIME | Auto-set by GORM |
| `last_login` | DATETIME | Updated on each login |

### `sessions`

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER | Primary key |
| `user_id` | INTEGER | Foreign key → users.id |
| `token` | TEXT | 32-byte hex, unique |
| `expires_at` | DATETIME | 15 minutes from creation |
| `created_at` | DATETIME | Auto-set |

---

## Security Notes

- Passwords are hashed with **bcrypt** at cost 12 (intentionally slow).
- Session tokens are generated with `crypto/rand` (cryptographically secure).
- 2FA requires the current TOTP code even to **disable** 2FA.
- Account lockout is enforced server-side in the database, not just in memory.
- GORM uses parameterised queries — no SQL injection risk.

---

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `DB_PATH` | `/data/auth.db` | Path to SQLite database file |

---

## Troubleshooting

### `panic: runtime error: invalid memory address or nil pointer dereference` in readline

**Cause:** This crash occurs when the app is started without a proper interactive TTY. The `chzyer/readline` library expects a real terminal to render the prompt; without one it writes to a `nil` writer and panics.

**Fix:** Always start the container with both `-i` (stdin) and `-t` (TTY) flags:

```bash
docker compose run -it --rm app
```

The `docker-compose.yml` already includes `stdin_open: true` and `tty: true` for `docker compose up` scenarios, but `docker compose run` still requires explicit `-it` flags.

---

### `version` attribute warning in Docker Compose

If you see:
```
the attribute `version` is obsolete, it will be ignored
```
This is harmless. The `version` key has been removed from `docker-compose.yml` as it is no longer required by modern Docker Compose (v2+).

---

## Tech Stack

| Tool | Purpose |
|------|---------|
| [Go 1.21](https://golang.org) | Language |
| [GORM](https://gorm.io) + [go-sqlite3](https://github.com/mattn/go-sqlite3) | ORM + SQLite driver |
| [bcrypt](https://pkg.go.dev/golang.org/x/crypto/bcrypt) | Password hashing |
| [pquerna/otp](https://github.com/pquerna/otp) | TOTP generation + validation |
| [skip2/go-qrcode](https://github.com/skip2/go-qrcode) | QR code rendering |
| [chzyer/readline](https://github.com/chzyer/readline) | Interactive CLI (history, tab-completion) |
| [Docker](https://docker.com) | Containerisation |
