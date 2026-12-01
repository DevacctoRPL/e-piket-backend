package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"e-piket-be/config"
	"e-piket-be/internal/models"

	"github.com/gofiber/fiber/v3"
)

// SiswaHandler coordinates student absence synchronization, querying, and real-time cleanup.
type SiswaHandler struct {
	smartPresenceURL string
}

// NewSiswaHandler constructs a new SiswaHandler instance.
func NewSiswaHandler() *SiswaHandler {
	return &SiswaHandler{
		smartPresenceURL: "https://api.smart-presence.smkpluspnb.sch.id/api/v1/public/logs",
	}
}

// SmartPresenceResponse models the envelope returned by the external Smart Presence API.
type SmartPresenceResponse struct {
	Date    string                 `json:"date"`
	Message string                 `json:"message"`
	Data    []SmartPresenceStudent `json:"data"`
}

// SmartPresenceStudent models an individual student payload from the external attendance system.
type SmartPresenceStudent struct {
	ID          int64  `json:"id"`
	NISN        string `json:"nisn"`
	FullName    string `json:"full_name"`
	ClassGroup  string `json:"class_group"`
	ParentPhone string `json:"parent_phone"`
	Status      string `json:"status"`
	ClockInTime string `json:"clock_in_time"`
}

// UpdateKeteranganInput defines the payload for updating an individual student's absence note.
type UpdateKeteranganInput struct {
	Keterangan string `json:"keterangan"`
}

// determineDefaultKeterangan assigns initial category based on academic cohort:
// 11th grade (XI) defaults to "PKL", while 10th (X) and 12th (XII) default to "-".
func determineDefaultKeterangan(classGroup string) string {
	cg := strings.ToUpper(strings.TrimSpace(classGroup))
	if strings.HasPrefix(cg, "XII") {
		return "-"
	}
	if strings.HasPrefix(cg, "XI") {
		return "PKL"
	}
	if strings.HasPrefix(cg, "X") {
		return "-"
	}
	return "-"
}

// fetchAndSyncSmartPresence imports unclocked students from Smart Presence into the local database.
func (h *SiswaHandler) fetchAndSyncSmartPresence(targetDate string) error {
	client := &http.Client{Timeout: 15 * time.Second}
	url := fmt.Sprintf("%s?status=belum_absen", h.smartPresenceURL)

	resp, err := client.Get(url)
	if err != nil {
		log.Printf("Failed to reach Smart Presence API: %v", err)
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Smart Presence API returned HTTP %d", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var spResp SmartPresenceResponse
	if err := json.Unmarshal(bodyBytes, &spResp); err != nil {
		return err
	}

	if len(spResp.Data) == 0 {
		return nil
	}

	var existingStudents []models.StudentAbsence
	config.DB.Where("tanggal = ?", targetDate).Find(&existingStudents)
	existingMap := make(map[int64]bool)
	for _, s := range existingStudents {
		existingMap[s.StudentID] = true
	}

	var newRecords []models.StudentAbsence
	for _, student := range spResp.Data {
		if existingMap[student.ID] {
			continue
		}

		defaultKet := determineDefaultKeterangan(student.ClassGroup)

		newRecords = append(newRecords, models.StudentAbsence{
			Tanggal:    targetDate,
			StudentID:  student.ID,
			NISN:       student.NISN,
			NamaSiswa:  student.FullName,
			Kelas:      student.ClassGroup,
			NoHPOrtu:   student.ParentPhone,
			Keterangan: defaultKet,
		})
	}

	if len(newRecords) > 0 {
		if err := config.DB.CreateInBatches(newRecords, 100).Error; err != nil {
			log.Printf("Failed to batch insert student absence records: %v", err)
			return err
		}
	}

	return nil
}

// CleanPresentStudents checks for newly clocked-in students and deletes them from today's absence list.
func (h *SiswaHandler) CleanPresentStudents(targetDate string) error {
	client := &http.Client{Timeout: 5 * time.Second}

	for _, status := range []string{"hadir", "telat"} {
		url := fmt.Sprintf("%s?status=%s", h.smartPresenceURL, status)
		resp, err := client.Get(url)
		if err != nil {
			continue
		}
		bodyBytes, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			continue
		}

		var spResp SmartPresenceResponse
		if err := json.Unmarshal(bodyBytes, &spResp); err != nil {
			continue
		}

		if len(spResp.Data) > 0 {
			var idsToDelete []int64
			for _, st := range spResp.Data {
				idsToDelete = append(idsToDelete, st.ID)
			}
			if len(idsToDelete) > 0 {
				res := config.DB.Where("tanggal = ? AND student_id IN (?)", targetDate, idsToDelete).
					Delete(&models.StudentAbsence{})
				if res.RowsAffected > 0 {
					log.Printf("🗑️ [Real-Time Cleaner] Purged %d newly clocked-in students (%s)", res.RowsAffected, status)
				}
			}
		}
	}
	return nil
}

// StartBackgroundWorker starts a dedicated background goroutine polling Smart Presence every 5 seconds.
func (h *SiswaHandler) StartBackgroundWorker() {
	go func() {
		log.Println("⚡ Real-time presence background worker running (5-second polling interval)...")
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			today := time.Now().Format("2006-01-02")

			var countToday int64
			config.DB.Model(&models.StudentAbsence{}).Where("tanggal = ?", today).Count(&countToday)
			if countToday == 0 {
				_ = h.fetchAndSyncSmartPresence(today)
			} else {
				_ = h.CleanPresentStudents(today)
			}
		}
	}()
}

// GetAll retrieves absent students with pagination, search, status, and class filters.
func (h *SiswaHandler) GetAll(c fiber.Ctx) error {
	tanggal := strings.TrimSpace(c.Query("tanggal"))
	if tanggal == "" {
		tanggal = time.Now().Format("2006-01-02")
	}

	var countToday int64
	config.DB.Model(&models.StudentAbsence{}).Where("tanggal = ?", tanggal).Count(&countToday)

	todayStr := time.Now().Format("2006-01-02")
	if countToday == 0 && tanggal == todayStr {
		if err := h.fetchAndSyncSmartPresence(tanggal); err != nil {
			log.Printf("Smart Presence auto-sync warning: %v", err)
		}
	}

	search := strings.TrimSpace(c.Query("search"))
	kelasFilter := strings.TrimSpace(c.Query("kelas"))
	keteranganFilter := strings.TrimSpace(c.Query("keterangan"))

	query := config.DB.Model(&models.StudentAbsence{}).Where("tanggal = ?", tanggal)

	if search != "" {
		like := "%" + search + "%"
		query = query.Where("nama_siswa LIKE ? OR nisn LIKE ? OR no_hp_ortu LIKE ? OR kelas LIKE ?", like, like, like, like)
	}
	if kelasFilter != "" && strings.ToLower(kelasFilter) != "semua" {
		query = query.Where("kelas LIKE ?", "%"+kelasFilter+"%")
	}
	if keteranganFilter != "" && strings.ToLower(keteranganFilter) != "semua" {
		query = query.Where("keterangan = ?", keteranganFilter)
	}

	var totalFiltered int64
	query.Count(&totalFiltered)

	page, _ := strconv.Atoi(c.Query("page", "1"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	if limit < 1 || limit > 500 {
		limit = 50
	}
	offset := (page - 1) * limit

	var list []models.StudentAbsence
	if err := query.Order("kelas ASC, nama_siswa ASC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Failed to query student absence records: " + err.Error(),
		})
	}

	var summaryRaw []struct {
		Keterangan string
		Total      int
	}
	config.DB.Model(&models.StudentAbsence{}).
		Select("keterangan, count(*) as total").
		Where("tanggal = ?", tanggal).
		Group("keterangan").
		Scan(&summaryRaw)

	summaryMap := fiber.Map{
		"total_tidak_hadir": 0,
		"pkl":               0,
		"sakit":             0,
		"izin":              0,
		"alfa":              0,
		"dispen":            0,
		"belum_keterangan":  0,
	}

	totalAll := 0
	for _, s := range summaryRaw {
		totalAll += s.Total
		switch strings.ToUpper(s.Keterangan) {
		case "PKL":
			summaryMap["pkl"] = s.Total
		case "SAKIT":
			summaryMap["sakit"] = s.Total
		case "IZIN":
			summaryMap["izin"] = s.Total
		case "ALFA":
			summaryMap["alfa"] = s.Total
		case "DISPEN":
			summaryMap["dispen"] = s.Total
		case "-":
			summaryMap["belum_keterangan"] = s.Total
		}
	}
	summaryMap["total_tidak_hadir"] = totalAll

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"tanggal": tanggal,
		"summary": summaryMap,
		"pagination": fiber.Map{
			"current_page": page,
			"per_page":     limit,
			"total_items":  totalFiltered,
			"total_pages":  (totalFiltered + int64(limit) - 1) / int64(limit),
		},
		"data": list,
	})
}

// SyncManual triggers manual synchronization against the Smart Presence API for the current date.
func (h *SiswaHandler) SyncManual(c fiber.Ctx) error {
	today := time.Now().Format("2006-01-02")
	if err := h.fetchAndSyncSmartPresence(today); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Manual synchronization failed: " + err.Error(),
		})
	}

	var count int64
	config.DB.Model(&models.StudentAbsence{}).Where("tanggal = ?", today).Count(&count)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success":             true,
		"message":             "Synchronization completed",
		"tanggal":             today,
		"total_data_hari_ini": count,
	})
}

// UpdateKeterangan updates the status or remark for an individual student record.
// If marked as 'Hadir', the student is automatically purged from the absence list.
func (h *SiswaHandler) UpdateKeterangan(c fiber.Ctx) error {
	id := c.Params("id")
	var item models.StudentAbsence

	if err := config.DB.First(&item, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"success": false,
			"message": "Student record not found",
		})
	}

	var input UpdateKeteranganInput
	if err := c.Bind().JSON(&input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Invalid JSON format: " + err.Error(),
		})
	}

	input.Keterangan = strings.TrimSpace(input.Keterangan)
	if input.Keterangan == "" {
		input.Keterangan = "-"
	}

	// If marked as present, remove from absent list
	if strings.ToUpper(input.Keterangan) == "HADIR" {
		if err := config.DB.Delete(&item).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"message": "Failed to update record: " + err.Error(),
			})
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"success": true,
			"message": "Student marked as present and removed from absence list",
		})
	}

	item.Keterangan = input.Keterangan
	if err := config.DB.Save(&item).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Failed to update remark: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Student remark updated successfully",
		"data":    item,
	})
}
