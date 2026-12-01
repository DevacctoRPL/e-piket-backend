package middleware

import (
	"crypto/subtle"
	"strings"
	"sync"
	"time"

	"e-piket-be/config"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
)

type ipAttempt struct {
	count     int
	expiresAt time.Time
}

var (
	loginAttempts = make(map[string]*ipAttempt)
	mu            sync.Mutex
)

const (
	maxLoginAttempts = 5
	blockDuration    = 15 * time.Minute
)

// LoginRateLimiter restricts repeated authentication failures to 5 attempts per 15 minutes per IP.
func LoginRateLimiter() fiber.Handler {
	return func(c fiber.Ctx) error {
		ip := c.IP()
		now := time.Now()

		mu.Lock()
		attempt, exists := loginAttempts[ip]
		if exists {
			if now.After(attempt.expiresAt) {
				delete(loginAttempts, ip)
				exists = false
			} else if attempt.count >= maxLoginAttempts {
				remainingSeconds := int(time.Until(attempt.expiresAt).Seconds())
				mu.Unlock()
				return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
					"success":             false,
					"message":             "Too many failed attempts. Please try again later.",
					"retry_after_seconds": remainingSeconds,
				})
			}
		}
		mu.Unlock()

		return c.Next()
	}
}

// RecordFailedLogin registers an authentication failure for a given client IP.
func RecordFailedLogin(ip string) {
	mu.Lock()
	defer mu.Unlock()

	now := time.Now()
	attempt, exists := loginAttempts[ip]
	if !exists || now.After(attempt.expiresAt) {
		loginAttempts[ip] = &ipAttempt{
			count:     1,
			expiresAt: now.Add(blockDuration),
		}
		return
	}
	attempt.count++
}

// ResetLoginAttempts clears the failure count upon successful authentication.
func ResetLoginAttempts(ip string) {
	mu.Lock()
	defer mu.Unlock()
	delete(loginAttempts, ip)
}

// PresensiAPIKeyGuard validates incoming API keys via the 'X-API-Key' header or '?key=' query parameter.
func PresensiAPIKeyGuard() fiber.Handler {
	return func(c fiber.Ctx) error {
		expectedKey := "penus2026secret"
		if config.AppConfig != nil && config.AppConfig.PresensiAPIKey != "" {
			expectedKey = config.AppConfig.PresensiAPIKey
		}

		providedKey := strings.TrimSpace(c.Get("X-API-Key"))
		if providedKey == "" {
			providedKey = strings.TrimSpace(c.Query("key"))
		}

		if providedKey == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "Access denied: API key required (use X-API-Key header or ?key= parameter)",
			})
		}

		// Constant-time comparison to prevent timing side-channel attacks
		if subtle.ConstantTimeCompare([]byte(providedKey), []byte(expectedKey)) != 1 {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "Access denied: Invalid API key",
			})
		}

		return c.Next()
	}
}

// JWTProtected verifies Bearer JWT tokens and enforces same-day expiration constraints.
func JWTProtected() fiber.Handler {
	return func(c fiber.Ctx) error {
		authHeader := c.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "Access denied: Authorization token missing",
			})
		}

		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		secret := "epiket_smkpluspenus_super_secret_jwt_2026"
		if config.AppConfig != nil && config.AppConfig.JWTSecret != "" {
			secret = config.AppConfig.JWTSecret
		}

		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fiber.ErrUnauthorized
			}
			return []byte(secret), nil
		})

		if err != nil || !token.Valid {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "Session expired or invalid. Please re-authenticate using today's token.",
			})
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "Malformed token claims",
			})
		}

		// Ensure the token was issued on the current calendar date
		today := time.Now().Format("2006-01-02")
		if loginDate, ok := claims["login_date"].(string); !ok || loginDate != today {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "Session expired. Daily tokens are invalidated at midnight.",
			})
		}

		c.Locals("user_id", claims["user_id"])
		c.Locals("email", claims["email"])
		c.Locals("role", claims["role"])
		c.Locals("login_date", claims["login_date"])

		return c.Next()
	}
}
