package handlers

import (
	"e-piket-be/config"
	"e-piket-be/internal/models"

	"github.com/gofiber/fiber/v3"
)

// UserHandler manages user accounts.
type UserHandler struct{}

// NewUserHandler constructs a new UserHandler instance.
func NewUserHandler() *UserHandler {
	return &UserHandler{}
}

// CreateUserInput defines the payload for creating a new user account.
type CreateUserInput struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

// GetAll retrieves all active user records.
func (h *UserHandler) GetAll(c fiber.Ctx) error {
	var users []models.User
	if err := config.DB.Find(&users).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Failed to retrieve user accounts: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    users,
	})
}

// Create stores a new user account in the database.
func (h *UserHandler) Create(c fiber.Ctx) error {
	var input CreateUserInput
	if err := c.Bind().JSON(&input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Invalid request payload: " + err.Error(),
		})
	}

	if input.Name == "" || input.Email == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Name and email are required fields",
		})
	}

	user := models.User{
		Name:  input.Name,
		Email: input.Email,
		Role:  input.Role,
	}

	if user.Role == "" {
		user.Role = "guru_piket"
	}

	if err := config.DB.Create(&user).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Failed to create user account: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"message": "User account created successfully",
		"data":    user,
	})
}
