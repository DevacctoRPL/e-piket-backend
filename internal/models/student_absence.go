package models

import "time"

// StudentAbsence represents daily student absence records synchronized from the school Smart Presence system.
type StudentAbsence struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Tanggal    string    `gorm:"type:varchar(20);index;not null" json:"tanggal"` // YYYY-MM-DD
	StudentID  int64     `gorm:"index" json:"student_id"`
	NISN       string    `gorm:"type:varchar(30)" json:"nisn"`
	NamaSiswa  string    `gorm:"type:varchar(150);not null" json:"nama_siswa"`
	Kelas      string    `gorm:"type:varchar(50);index;not null" json:"kelas"`
	NoHPOrtu   string    `gorm:"type:varchar(30)" json:"no_hp_ortu"`
	Keterangan string    `gorm:"type:varchar(50);not null;default:'-'" json:"keterangan"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
