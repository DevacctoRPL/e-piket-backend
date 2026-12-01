package handlers

import (
	"strings"
	"time"

	"e-piket-be/config"
	"e-piket-be/internal/models"

	"github.com/gofiber/fiber/v3"
)

// JamKosongHandler manages vacant class schedule entries and substitute teacher assignments.
type JamKosongHandler struct{}

// NewJamKosongHandler constructs a new JamKosongHandler instance.
func NewJamKosongHandler() *JamKosongHandler {
	return &JamKosongHandler{}
}

// JamKosongInput defines the expected payload for creating or editing substitute teacher assignments.
type JamKosongInput struct {
	Kelas          string `json:"kelas"`
	JamKe          string `json:"jam_ke"`
	GuruTidakHadir string `json:"guru_tidak_hadir"`
	GuruPengganti  string `json:"guru_pengganti"`
}

// GetAll retrieves substitute teacher entries filtered by date (defaults to today) and search terms.
func (h *JamKosongHandler) GetAll(c fiber.Ctx) error {
	tanggal := strings.TrimSpace(c.Query("tanggal"))
	if tanggal == "" {
		tanggal = time.Now().Format("2006-01-02")
	}

	search := strings.TrimSpace(c.Query("search"))

	query := config.DB.Where("tanggal = ?", tanggal)
	if search != "" {
		like := "%" + search + "%"
		query = query.Where(
			"kelas LIKE ? OR jam_ke LIKE ? OR guru_tidak_hadir LIKE ? OR guru_pengganti LIKE ?",
			like, like, like, like,
		)
	}

	var list []models.JamKosong
	if err := query.Order("id DESC").Find(&list).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Failed to retrieve vacant class records: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"tanggal": tanggal,
		"total":   len(list),
		"data":    list,
	})
}

// GetByID retrieves a single substitute teacher entry by its primary key.
func (h *JamKosongHandler) GetByID(c fiber.Ctx) error {
	id := c.Params("id")
	var item models.JamKosong

	if err := config.DB.First(&item, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"success": false,
			"message": "Record not found",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    item,
	})
}

// Create stores a new substitute teacher assignment for the current date.
func (h *JamKosongHandler) Create(c fiber.Ctx) error {
	var input JamKosongInput
	if err := c.Bind().JSON(&input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Invalid JSON format: " + err.Error(),
		})
	}

	input.Kelas = strings.TrimSpace(input.Kelas)
	input.JamKe = strings.TrimSpace(input.JamKe)
	input.GuruTidakHadir = strings.TrimSpace(input.GuruTidakHadir)
	input.GuruPengganti = strings.TrimSpace(input.GuruPengganti)

	if input.Kelas == "" || input.JamKe == "" || input.GuruTidakHadir == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Class, period, and absent teacher are required fields",
		})
	}

	if input.GuruPengganti == "" {
		input.GuruPengganti = "Belum Ada"
	}

	today := time.Now().Format("2006-01-02")

	item := models.JamKosong{
		Tanggal:        today,
		Kelas:          input.Kelas,
		JamKe:          input.JamKe,
		GuruTidakHadir: input.GuruTidakHadir,
		GuruPengganti:  input.GuruPengganti,
	}

	if err := config.DB.Create(&item).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Failed to create entry: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"message": "Substitute assignment recorded successfully",
		"data":    item,
	})
}

// Update modifies an existing substitute teacher assignment by its primary key.
func (h *JamKosongHandler) Update(c fiber.Ctx) error {
	id := c.Params("id")
	var item models.JamKosong

	if err := config.DB.First(&item, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"success": false,
			"message": "Record not found",
		})
	}

	var input JamKosongInput
	if err := c.Bind().JSON(&input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Invalid JSON format: " + err.Error(),
		})
	}

	if strings.TrimSpace(input.Kelas) != "" {
		item.Kelas = strings.TrimSpace(input.Kelas)
	}
	if strings.TrimSpace(input.JamKe) != "" {
		item.JamKe = strings.TrimSpace(input.JamKe)
	}
	if strings.TrimSpace(input.GuruTidakHadir) != "" {
		item.GuruTidakHadir = strings.TrimSpace(input.GuruTidakHadir)
	}
	if strings.TrimSpace(input.GuruPengganti) != "" {
		item.GuruPengganti = strings.TrimSpace(input.GuruPengganti)
	}

	if err := config.DB.Save(&item).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Failed to update record: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Record updated successfully",
		"data":    item,
	})
}

// Delete removes a substitute teacher assignment by its primary key.
func (h *JamKosongHandler) Delete(c fiber.Ctx) error {
	id := c.Params("id")
	var item models.JamKosong

	if err := config.DB.First(&item, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"success": false,
			"message": "Record not found",
		})
	}

	if err := config.DB.Delete(&item).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Failed to delete record: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Record deleted successfully",
	})
}
