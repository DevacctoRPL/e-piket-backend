package handlers

import (
	"crypto/subtle"
	"strings"
	"time"

	"e-piket-be/config"
	"e-piket-be/internal/middleware"
	"e-piket-be/internal/models"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
)

// AuthHandler handles authentication operations and token distribution.
type AuthHandler struct{}

// NewAuthHandler constructs a new AuthHandler instance.
func NewAuthHandler() *AuthHandler {
	return &AuthHandler{}
}

// LoginInput defines the expected payload for teacher login.
type LoginInput struct {
	Email string `json:"email"`
	Token string `json:"token"`
}

// GetPublicDailyToken provides today's 4-character token for external integration with the Smart Presence client.
func (h *AuthHandler) GetPublicDailyToken(c fiber.Ctx) error {
	dailyToken, err := config.GetOrCreateTodayToken(config.DB)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Failed to prepare daily token",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Daily access token active",
		"data": fiber.Map{
			"tanggal":      dailyToken.Tanggal,
			"token":        dailyToken.Token,
			"berlaku_akun": "smkpluspenus@gmail.com",
		},
	})
}

// Login authenticates the school account against the active daily access token.
func (h *AuthHandler) Login(c fiber.Ctx) error {
	var input LoginInput
	if err := c.Bind().JSON(&input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Invalid JSON payload",
		})
	}

	email := strings.ToLower(strings.TrimSpace(input.Email))
	inputToken := strings.ToUpper(strings.TrimSpace(input.Token))

	if email == "" || inputToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Email and token are required",
		})
	}

	if len(inputToken) != 4 {
		middleware.RecordFailedLogin(c.IP())
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Invalid credentials",
		})
	}

	var user models.User
	userErr := config.DB.Where("email = ?", email).First(&user).Error

	dailyToken, tokenErr := config.GetOrCreateTodayToken(config.DB)
	if tokenErr != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Internal error verifying token",
		})
	}

	// Constant-time check against timing side channels
	tokenMatch := subtle.ConstantTimeCompare([]byte(inputToken), []byte(dailyToken.Token)) == 1

	if userErr != nil || !tokenMatch {
		middleware.RecordFailedLogin(c.IP())
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Invalid email or daily token",
		})
	}

	middleware.ResetLoginAttempts(c.IP())

	// Issue JWT token with expiration constrained to the end of the current day (23:59:59)
	now := time.Now()
	endOfDay := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())

	secret := "epiket_smkpluspenus_super_secret_jwt_2026"
	if config.AppConfig != nil && config.AppConfig.JWTSecret != "" {
		secret = config.AppConfig.JWTSecret
	}

	claims := jwt.MapClaims{
		"user_id":    user.ID,
		"name":       user.Name,
		"email":      user.Email,
		"role":       user.Role,
		"login_date": dailyToken.Tanggal,
		"iat":        now.Unix(),
		"exp":        endOfDay.Unix(),
	}

	jwtToken := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signedToken, err := jwtToken.SignedString([]byte(secret))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Failed to generate authorization token",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Login successful",
		"data": fiber.Map{
			"access_token": signedToken,
			"tanggal":      dailyToken.Tanggal,
			"expires_at":   endOfDay.Format("2006-01-02 15:04:05"),
			"user": fiber.Map{
				"id":    user.ID,
				"name":  user.Name,
				"email": user.Email,
				"role":  user.Role,
			},
		},
	})
}

// Me returns the authenticated user identity extracted from the verified JWT claims.
func (h *AuthHandler) Me(c fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data": fiber.Map{
			"user_id":    c.Locals("user_id"),
			"email":      c.Locals("email"),
			"role":       c.Locals("role"),
			"login_date": c.Locals("login_date"),
		},
	})
}
