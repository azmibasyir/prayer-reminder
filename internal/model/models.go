package model

import "time"

// Reminder adalah jadwal pengingat harian.
type Reminder struct {
	ID           int64     `json:"id"`
	UserID       string    `json:"user_id"`
	Title        string    `json:"title"`
	CityID       string    `json:"city_id"`
	CityName     string    `json:"city_name"`
	Time         string    `json:"time"` // HH:MM, timezone reminder
	Recurrence   string    `json:"recurrence"`
	Email        string    `json:"email"`
	Enabled      bool      `json:"enabled"`
	LastSentDate string    `json:"last_sent_date"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Run adalah audit satu eksekusi reminder.
type Run struct {
	ID           int64      `json:"id"`
	ReminderID   int64      `json:"reminder_id"`
	RunDate      string     `json:"run_date"`
	Status       string     `json:"status"` // success | failed | skipped
	ProviderUsed string     `json:"provider_used"`
	AIUsed       bool       `json:"ai_used"`
	Error        string     `json:"error,omitempty"`
	SentAt       *time.Time `json:"sent_at,omitempty"`
}

// PrayerTimes adalah jadwal sholat satu hari (string HH:MM).
type PrayerTimes struct {
	CityID   string `json:"city_id"`
	CityName string `json:"city_name"`
	Date     string `json:"date"`
	Provider string `json:"provider"`
	Imsak    string `json:"imsak"`
	Subuh    string `json:"subuh"`
	Terbit   string `json:"terbit"`
	Dhuha    string `json:"dhuha"`
	Dzuhur   string `json:"dzuhur"`
	Ashar    string `json:"ashar"`
	Maghrib  string `json:"maghrib"`
	Isya     string `json:"isya"`
}
