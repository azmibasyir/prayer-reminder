package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"prayer-reminder/internal/model"
	"prayer-reminder/internal/store"
)

// Sentinel error.
var (
	ErrValidation = errors.New("validasi gagal")
	ErrNotFound   = errors.New("reminder tidak ditemukan")
	ErrMailFailed = errors.New("gagal mengirim email")
)

// ReminderService mengatur CRUD + eksekusi reminder.
type ReminderService struct {
	repo    *store.Repo
	fetcher PrayerFetcher
	ai      AIComposer // nil = AI dimatikan
	mailer  Mailer
	tz      *time.Location
	now     func() time.Time // injectable untuk test
}

func NewReminderService(repo *store.Repo, fetcher PrayerFetcher, ai AIComposer, mailer Mailer, tz *time.Location) *ReminderService {
	return &ReminderService{repo: repo, fetcher: fetcher, ai: ai, mailer: mailer, tz: tz, now: time.Now}
}

// WithNow mengganti sumber waktu (test).
func (s *ReminderService) WithNow(now func() time.Time) *ReminderService {
	s.now = now
	return s
}

// Create membuat reminder.
func (s *ReminderService) Create(m *model.Reminder) (*model.Reminder, error) {
	if err := s.validate(m); err != nil {
		return nil, err
	}
	if m.Title == "" {
		m.Title = "Jadwal sholat harian"
	}
	if m.Recurrence == "" {
		m.Recurrence = "daily"
	}
	if m.UserID == "" {
		m.UserID = "owner"
	}
	if err := s.repo.CreateReminder(m); err != nil {
		return nil, err
	}
	return s.repo.GetReminder(m.ID)
}

func (s *ReminderService) validate(m *model.Reminder) error {
	if m.Email == "" {
		return ErrValidation
	}
	if _, _, err := parseHHMM(m.Time); err != nil {
		return ErrValidation
	}
	switch m.Recurrence {
	case "", "daily", "weekdays", "none":
	default:
		return ErrValidation
	}
	if m.CityID == "" || m.CityName == "" {
		return ErrValidation
	}
	return nil
}

func parseHHMM(s string) (int, int, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, 0, fmt.Errorf("format waktu harus HH:MM")
	}
	var h, m int
	if _, err := fmt.Sscanf(s, "%02d:%02d", &h, &m); err != nil {
		return 0, 0, err
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, fmt.Errorf("waktu di luar rentang")
	}
	return h, m, nil
}

// List daftar reminder.
func (s *ReminderService) List() ([]model.Reminder, error) { return s.repo.ListReminders() }

// Get satu reminder.
func (s *ReminderService) Get(id int64) (*model.Reminder, error) {
	m, err := s.repo.GetReminder(id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	return m, err
}

// Update mengubah reminder.
func (s *ReminderService) Update(m *model.Reminder) (*model.Reminder, error) {
	if err := s.validate(m); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateReminder(m); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return s.repo.GetReminder(m.ID)
}

// Delete menghapus reminder.
func (s *ReminderService) Delete(id int64) error {
	err := s.repo.DeleteReminder(id)
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

// Now mengembalikan waktu sekarang di timezone aplikasi.
func (s *ReminderService) Now() time.Time { return s.now().In(s.tz) }

// RunDue menjalankan semua reminder yang jatuh tempo saat ini.
func (s *ReminderService) RunDue(ctx context.Context) {
	now := s.Now()
	hhmm := now.Format("15:04")
	today := now.Format("2006-01-02")
	due, err := s.repo.DueReminders(hhmm, today)
	if err != nil {
		log.Printf("run due: query error: %v", err)
		return
	}
	for i := range due {
		if err := s.runOne(ctx, &due[i], today, false); err != nil {
			log.Printf("reminder %d gagal: %v", due[i].ID, err)
		}
	}
}

// SendNow memaksa pengiriman satu reminder (manual trigger untuk testing).
func (s *ReminderService) SendNow(ctx context.Context, id int64) (*model.Run, error) {
	m, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	today := s.Now().Format("2006-01-02")
	if err := s.runOne(ctx, m, today, true); err != nil {
		return nil, err
	}
	runs, err := s.repo.ListRuns(id)
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	return &runs[0], nil
}

// runOne menjalankan satu reminder. force=true mengabaikan idempotency & jadwal (send-now).
func (s *ReminderService) runOne(ctx context.Context, m *model.Reminder, runDate string, force bool) error {
	if !force {
		if m.Recurrence == "weekdays" {
			weekday := s.Now().Weekday()
			if weekday == time.Saturday || weekday == time.Sunday {
				return nil
			}
		}
	}

	// Idempotency: skip kalau sudah ada run SUCCESS untuk tanggal ini (dan bukan force).
	if !force {
		if runs, err := s.repo.ListRuns(m.ID); err == nil {
			for _, r := range runs {
				if r.RunDate == runDate && r.Status == "success" {
					return nil
				}
			}
		}
	}

	pt, err := s.fetchPrayer(ctx, m.CityID, m.CityName, runDate)
	if err != nil {
		// fallback: coba cache terakhir
		if cached, cerr := s.repo.GetCache(m.CityID, runDate); cerr == nil && cached != nil {
			pt = cached
		} else {
			_, _ = s.repo.ClaimRun(m.ID, uniqueRunDate(runDate, s.now()), "failed", "", err.Error(), false)
			return err
		}
	}

	subject := fmt.Sprintf("🕌 Jadwal Sholat — %s, %s", pt.CityName, pt.Date)
	body := TemplateEmail(pt)
	aiUsed := false
	if s.ai != nil {
		if subj, html, err := s.ai.Compose(ctx, pt); err == nil {
			subject, body = subj, html
			aiUsed = true
		} else {
			log.Printf("reminder %d: AI gagal, pakai template: %v", m.ID, err)
		}
	}

	if err := s.mailer.Send(m.Email, subject, body); err != nil {
		_, _ = s.repo.ClaimRun(m.ID, uniqueRunDate(runDate, s.now()), "failed", pt.Provider, "mail: "+err.Error(), aiUsed)
		return fmt.Errorf("%w: %v", ErrMailFailed, err)
	}

	now := s.now()
	provider := pt.Provider
	if provider == "" {
		provider = "cache"
	}
	// Klaim + tandai sukses dalam satu baris (UNIQUE mencegah kirim dobel).
	key := runDate
	if force {
		key = uniqueRunDate(runDate, now)
	}
	run, err := s.repo.ClaimRun(m.ID, key, "success", provider, "", aiUsed)
	if err != nil {
		if errors.Is(err, store.ErrAlreadyRun) {
			return nil
		}
		return err
	}
	return s.repo.CompleteRun(run.ID, m.ID, runDate, now)
}

// uniqueRunDate memberi suffix waktu agar run gagal (atau force) tidak bentrok UNIQUE dengan run sukses.
func uniqueRunDate(runDate string, now time.Time) string {
	return runDate + "#" + now.Format("150405.000")
}

// fetchPrayer: cache → chain provider → cache.
func (s *ReminderService) fetchPrayer(ctx context.Context, cityID, cityName, date string) (*model.PrayerTimes, error) {
	if cached, err := s.repo.GetCache(cityID, date); err == nil && cached != nil {
		cached.CityName = cityName
		return cached, nil
	}
	pt, err := s.fetcher.Fetch(ctx, cityID, cityName, date)
	if err != nil {
		return nil, fmt.Errorf("jadwal sholat: %w", err)
	}
	_ = s.repo.PutCache(pt)
	return pt, nil
}

// PreviewPrayer mengambil jadwal untuk UI/debug (cache → provider).
func (s *ReminderService) PreviewPrayer(ctx context.Context, cityID, cityName, date string) (*model.PrayerTimes, error) {
	if date == "" {
		date = s.Now().Format("2006-01-02")
	}
	return s.fetchPrayer(ctx, cityID, cityName, date)
}

// Runs mengembalikan riwayat run.
func (s *ReminderService) Runs(id int64) ([]model.Run, error) {
	if _, err := s.Get(id); err != nil {
		return nil, err
	}
	return s.repo.ListRuns(id)
}
