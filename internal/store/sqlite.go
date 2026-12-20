package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"prayer-reminder/internal/model"
)

// ErrNotFound menandakan baris tidak ada.
var ErrNotFound = errors.New("not found")

// ErrAlreadyRun menandakan reminder sudah dijalankan hari itu (idempotency).
var ErrAlreadyRun = errors.New("already run today")

// Open membuka SQLite + PRAGMA + migrasi.
func Open(path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(time.Hour)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if err := Migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func Migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS reminders (
			id             INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id        TEXT NOT NULL DEFAULT 'owner',
			title          TEXT NOT NULL,
			city_id        TEXT NOT NULL,
			city_name      TEXT NOT NULL,
			time           TEXT NOT NULL,
			recurrence     TEXT NOT NULL DEFAULT 'daily'
			               CHECK (recurrence IN ('daily','weekdays','none')),
			email          TEXT NOT NULL,
			enabled        INTEGER NOT NULL DEFAULT 1,
			last_sent_date TEXT NOT NULL DEFAULT '',
			created_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS reminder_runs (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			reminder_id   INTEGER NOT NULL REFERENCES reminders(id) ON DELETE CASCADE,
			run_date      TEXT NOT NULL,
			status        TEXT NOT NULL CHECK (status IN ('success','failed','skipped')),
			provider_used TEXT NOT NULL DEFAULT '',
			ai_used       INTEGER NOT NULL DEFAULT 0,
			error         TEXT NOT NULL DEFAULT '',
			sent_at       TIMESTAMP,
			UNIQUE (reminder_id, run_date)
		)`,
		`CREATE TABLE IF NOT EXISTS prayer_cache (
			city_id   TEXT NOT NULL,
			date      TEXT NOT NULL,
			imsak     TEXT NOT NULL DEFAULT '',
			subuh     TEXT NOT NULL DEFAULT '',
			terbit    TEXT NOT NULL DEFAULT '',
			dhuha     TEXT NOT NULL DEFAULT '',
			dzuhur    TEXT NOT NULL DEFAULT '',
			ashar     TEXT NOT NULL DEFAULT '',
			maghrib   TEXT NOT NULL DEFAULT '',
			isya      TEXT NOT NULL DEFAULT '',
			fetched_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (city_id, date)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_reminder ON reminder_runs(reminder_id, run_date)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}
	return nil
}

// isUniqueErr mendeteksi UNIQUE constraint (idempotency).
func isUniqueErr(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unique constraint")
}

// Repo adalah repository gabungan untuk reminders, runs, cache.
type Repo struct{ db *sql.DB }

func NewRepo(db *sql.DB) *Repo { return &Repo{db: db} }

// CreateReminder menyimpan reminder baru.
func (r *Repo) CreateReminder(m *model.Reminder) error {
	res, err := r.db.Exec(`INSERT INTO reminders
		(user_id, title, city_id, city_name, time, recurrence, email, enabled)
		VALUES (?,?,?,?,?,?,?,?)`,
		m.UserID, m.Title, m.CityID, m.CityName, m.Time, m.Recurrence, m.Email, m.Enabled)
	if err != nil {
		return err
	}
	m.ID, _ = res.LastInsertId()
	return nil
}

const reminderCols = `id, user_id, title, city_id, city_name, time, recurrence, email, enabled, last_sent_date, created_at, updated_at`

func scanReminder(sc interface{ Scan(...any) error }) (*model.Reminder, error) {
	var m model.Reminder
	err := sc.Scan(&m.ID, &m.UserID, &m.Title, &m.CityID, &m.CityName, &m.Time,
		&m.Recurrence, &m.Email, &m.Enabled, &m.LastSentDate, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *Repo) GetReminder(id int64) (*model.Reminder, error) {
	return scanReminder(r.db.QueryRow(`SELECT `+reminderCols+` FROM reminders WHERE id = ?`, id))
}

func (r *Repo) ListReminders() ([]model.Reminder, error) {
	rows, err := r.db.Query(`SELECT ` + reminderCols + ` FROM reminders ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Reminder{}
	for rows.Next() {
		m, err := scanReminder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// UpdateReminder memperbarui field tertentu (title/time/recurrence/email/enabled/city).
func (r *Repo) UpdateReminder(m *model.Reminder) error {
	res, err := r.db.Exec(`UPDATE reminders SET
		title=?, city_id=?, city_name=?, time=?, recurrence=?, email=?, enabled=?,
		updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		m.Title, m.CityID, m.CityName, m.Time, m.Recurrence, m.Email, m.Enabled, m.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repo) DeleteReminder(id int64) error {
	res, err := r.db.Exec(`DELETE FROM reminders WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DueReminders mengembalikan reminder aktif yang time <= HH:MM now dan belum dikirim hari ini.
func (r *Repo) DueReminders(hhmm, today string) ([]model.Reminder, error) {
	rows, err := r.db.Query(`SELECT `+reminderCols+` FROM reminders
		WHERE enabled = 1 AND time <= ? AND last_sent_date <> ?
		ORDER BY id`, hhmm, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Reminder{}
	for rows.Next() {
		m, err := scanReminder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// ClaimRun mengklaim satu eksekusi untuk (reminder_id, run_date).
// Mengembalikan ErrAlreadyRun kalau sudah ada run hari itu.
func (r *Repo) ClaimRun(reminderID int64, runDate, status, provider, errMsg string, aiUsed bool) (*model.Run, error) {
	res, err := r.db.Exec(`INSERT INTO reminder_runs (reminder_id, run_date, status, provider_used, ai_used, error)
		VALUES (?,?,?,?,?,?)`, reminderID, runDate, status, provider, aiUsed, errMsg)
	if err != nil {
		if isUniqueErr(err) {
			return nil, ErrAlreadyRun
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &model.Run{ID: id, ReminderID: reminderID, RunDate: runDate, Status: status, ProviderUsed: provider, AIUsed: aiUsed, Error: errMsg}, nil
}

// CompleteRun menandai run sukses + sent_at, lalu update last_sent_date.
func (r *Repo) CompleteRun(runID, reminderID int64, runDate string, sentAt time.Time) error {
	if _, err := r.db.Exec(`UPDATE reminder_runs SET status='success', sent_at=? WHERE id=?`, sentAt, runID); err != nil {
		return err
	}
	_, err := r.db.Exec(`UPDATE reminders SET last_sent_date=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, runDate, reminderID)
	return err
}

// FailRun menandai run gagal (tidak menandai last_sent_date agar bisa dicoba lagi).
func (r *Repo) FailRun(runID int64, errMsg string) error {
	_, err := r.db.Exec(`UPDATE reminder_runs SET status='failed', error=? WHERE id=?`, errMsg, runID)
	return err
}

// ListRuns mengembalikan riwayat run reminder.
func (r *Repo) ListRuns(reminderID int64) ([]model.Run, error) {
	rows, err := r.db.Query(`SELECT id, reminder_id, run_date, status, provider_used, ai_used, error, sent_at
		FROM reminder_runs WHERE reminder_id = ? ORDER BY id DESC`, reminderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Run{}
	for rows.Next() {
		var run model.Run
		if err := rows.Scan(&run.ID, &run.ReminderID, &run.RunDate, &run.Status, &run.ProviderUsed, &run.AIUsed, &run.Error, &run.SentAt); err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// GetCache mengambil jadwal dari cache; nil,kosong kalau belum ada.
func (r *Repo) GetCache(cityID, date string) (*model.PrayerTimes, error) {
	pt := &model.PrayerTimes{CityID: cityID, Date: date}
	err := r.db.QueryRow(`SELECT imsak, subuh, terbit, dhuha, dzuhur, ashar, maghrib, isya
		FROM prayer_cache WHERE city_id=? AND date=?`, cityID, date).
		Scan(&pt.Imsak, &pt.Subuh, &pt.Terbit, &pt.Dhuha, &pt.Dzuhur, &pt.Ashar, &pt.Maghrib, &pt.Isya)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pt.Provider = "cache"
	return pt, nil
}

// PutCache menyimpan jadwal ke cache (upsert).
func (r *Repo) PutCache(pt *model.PrayerTimes) error {
	_, err := r.db.Exec(`INSERT INTO prayer_cache
		(city_id, date, imsak, subuh, terbit, dhuha, dzuhur, ashar, maghrib, isya)
		VALUES (?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(city_id, date) DO UPDATE SET
		imsak=excluded.imsak, subuh=excluded.subuh, terbit=excluded.terbit, dhuha=excluded.dhuha,
		dzuhur=excluded.dzuhur, ashar=excluded.ashar, maghrib=excluded.maghrib, isya=excluded.isya,
		fetched_at=CURRENT_TIMESTAMP`,
		pt.CityID, pt.Date, pt.Imsak, pt.Subuh, pt.Terbit, pt.Dhuha, pt.Dzuhur, pt.Ashar, pt.Maghrib, pt.Isya)
	return err
}
