package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"prayer-reminder/internal/config"
	httpx "prayer-reminder/internal/http"
	"prayer-reminder/internal/model"
	"prayer-reminder/internal/service"
	"prayer-reminder/internal/store"
)

type fakeFetcher struct{}

func (f *fakeFetcher) Fetch(ctx context.Context, cityID, cityName, date string) (*model.PrayerTimes, error) {
	return &model.PrayerTimes{
		CityID: cityID, CityName: cityName, Date: date, Provider: "myquran",
		Imsak: "04:02", Subuh: "04:12", Terbit: "05:32", Dhuha: "06:01",
		Dzuhur: "11:53", Ashar: "15:19", Maghrib: "18:07", Isya: "19:23",
	}, nil
}

type fakeMailer struct{ sent int }

func (m *fakeMailer) Send(to, subject, html string) error { m.sent++; return nil }

func jakarta() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

func newServer(t *testing.T) (http.Handler, config.Config, *fakeMailer) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	repo := store.NewRepo(db)
	mail := &fakeMailer{}
	cfg := config.Load()
	svc := service.NewReminderService(repo, &fakeFetcher{}, nil, mail, jakarta())
	return httpx.NewServer(svc, cfg, jakarta()).Routes(), cfg, mail
}

func req(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, path, &buf)
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestCreateDefaultsJakarta330(t *testing.T) {
	h, _, _ := newServer(t)
	rec := req(t, h, "POST", "/api/reminders", map[string]any{"title": "Subuh"})
	if rec.Code != 201 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Reminder struct {
			CityName string `json:"city_name"`
			Time     string `json:"time"`
			Email    string `json:"email"`
		} `json:"reminder"`
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Reminder.CityName != "KOTA JAKARTA" || out.Reminder.Time != "03:30" || out.Reminder.Email != "azmibasyir@gmail.com" {
		t.Fatalf("defaults = %+v", out.Reminder)
	}
}

func TestCRUDAndSendNow(t *testing.T) {
	h, _, mail := newServer(t)
	rec := req(t, h, "POST", "/api/reminders", map[string]any{"title": "A"})
	if rec.Code != 201 {
		t.Fatal("create failed")
	}
	var out struct {
		Reminder struct {
			ID int64 `json:"id"`
		} `json:"reminder"`
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	id := out.Reminder.ID

	rec = req(t, h, "GET", "/api/reminders/1", nil)
	if rec.Code != 200 {
		t.Fatalf("get = %d", rec.Code)
	}
	rec = req(t, h, "PATCH", "/api/reminders/1", map[string]any{"time": "04:00"})
	if rec.Code != 200 {
		t.Fatalf("patch = %d", rec.Code)
	}
	rec = req(t, h, "POST", "/api/reminders/1/send-now", nil)
	if rec.Code != 200 {
		t.Fatalf("send-now = %d body=%s", rec.Code, rec.Body.String())
	}
	if mail.sent != 1 {
		t.Fatalf("mail sent = %d, want 1", mail.sent)
	}
	_ = id

	rec = req(t, h, "DELETE", "/api/reminders/1", nil)
	if rec.Code != 204 {
		t.Fatalf("delete = %d", rec.Code)
	}
	rec = req(t, h, "GET", "/api/reminders/1", nil)
	if rec.Code != 404 {
		t.Fatalf("get deleted = %d, want 404", rec.Code)
	}
}

func TestValidationError(t *testing.T) {
	h, _, _ := newServer(t)
	rec := req(t, h, "POST", "/api/reminders", map[string]any{"title": "A", "time": "invalid"})
	if rec.Code != 400 {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestPrayersEndpoint(t *testing.T) {
	h, _, _ := newServer(t)
	rec := req(t, h, "GET", "/api/prayers?date=2026-12-19", nil)
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var pt model.PrayerTimes
	json.Unmarshal(rec.Body.Bytes(), &pt)
	if pt.Subuh != "04:12" || pt.CityName != "KOTA JAKARTA" {
		t.Fatalf("pt = %+v", pt)
	}
}
