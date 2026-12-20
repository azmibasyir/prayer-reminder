package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"prayer-reminder/internal/model"
	"prayer-reminder/internal/store"
)

type fakeFetcher struct {
	pt  *model.PrayerTimes
	err error
}

func (f *fakeFetcher) Fetch(ctx context.Context, cityID, cityName, date string) (*model.PrayerTimes, error) {
	if f.err != nil {
		return nil, f.err
	}
	pt := *f.pt
	pt.Date = date
	return &pt, nil
}

type fakeMailer struct{ sent []string }

func (m *fakeMailer) Send(to, subject, html string) error {
	m.sent = append(m.sent, to+"|"+subject)
	return nil
}

func jakarta() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

func newTest(t *testing.T, clock time.Time, f *fakeFetcher, mail *fakeMailer) (*ReminderService, *store.Repo, *model.Reminder) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	repo := store.NewRepo(db)
	svc := NewReminderService(repo, f, nil, mail, jakarta())
	svc.WithNow(func() time.Time { return clock })

	r, err := svc.Create(&model.Reminder{
		Title: "Jadwal", CityID: "city", CityName: "KOTA JAKARTA",
		Time: "03:30", Recurrence: "daily", Email: "azmibasyir@gmail.com", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, repo, r
}

func sample() *model.PrayerTimes {
	return &model.PrayerTimes{
		CityID: "city", CityName: "KOTA JAKARTA", Provider: "myquran",
		Imsak: "04:02", Subuh: "04:12", Terbit: "05:32", Dhuha: "06:01",
		Dzuhur: "11:53", Ashar: "15:19", Maghrib: "18:07", Isya: "19:23",
	}
}

func TestRunDueBeforeTimeNoSend(t *testing.T) {
	mail := &fakeMailer{}
	svc, _, _ := newTest(t, time.Date(2026, 12, 19, 3, 29, 0, 0, jakarta()), &fakeFetcher{pt: sample()}, mail)
	svc.RunDue(context.Background())
	if len(mail.sent) != 0 {
		t.Fatalf("sent %d, want 0 before 03:30", len(mail.sent))
	}
}

func TestRunDueAtTimeSendsOnce(t *testing.T) {
	mail := &fakeMailer{}
	svc, repo, r := newTest(t, time.Date(2026, 12, 19, 3, 30, 0, 0, jakarta()), &fakeFetcher{pt: sample()}, mail)
	svc.RunDue(context.Background())
	if len(mail.sent) != 1 {
		t.Fatalf("sent %d, want 1", len(mail.sent))
	}
	// tick berikutnya di hari yang sama → tidak kirim dobel
	svc.RunDue(context.Background())
	if len(mail.sent) != 1 {
		t.Fatalf("sent %d after second tick, want 1 (idempotent)", len(mail.sent))
	}
	runs, _ := repo.ListRuns(r.ID)
	if len(runs) != 1 || runs[0].Status != "success" {
		t.Fatalf("runs = %+v", runs)
	}
}

func TestRunNextDaySendsAgain(t *testing.T) {
	mail := &fakeMailer{}
	svc, _, _ := newTest(t, time.Date(2026, 12, 19, 3, 30, 0, 0, jakarta()), &fakeFetcher{pt: sample()}, mail)
	svc.RunDue(context.Background())
	svc.WithNow(func() time.Time { return time.Date(2026, 12, 20, 3, 30, 0, 0, jakarta()) })
	svc.RunDue(context.Background())
	if len(mail.sent) != 2 {
		t.Fatalf("sent %d, want 2 across two days", len(mail.sent))
	}
}

func TestSendNowForce(t *testing.T) {
	mail := &fakeMailer{}
	svc, _, r := newTest(t, time.Date(2026, 12, 19, 3, 30, 0, 0, jakarta()), &fakeFetcher{pt: sample()}, mail)
	svc.RunDue(context.Background())
	svc.RunDue(context.Background()) // sukses 1x
	if len(mail.sent) != 1 {
		t.Fatalf("precondition sent=%d", len(mail.sent))
	}
	if _, err := svc.SendNow(context.Background(), r.ID); err != nil {
		t.Fatal(err)
	}
	if len(mail.sent) != 2 {
		t.Fatalf("send-now should force another send; sent=%d", len(mail.sent))
	}
}

func TestValidation(t *testing.T) {
	db, _ := store.Open(filepath.Join(t.TempDir(), "t.db"))
	defer db.Close()
	svc := NewReminderService(store.NewRepo(db), &fakeFetcher{pt: sample()}, nil, &fakeMailer{}, jakarta())
	bad := []model.Reminder{
		{Email: "a@b.c", Time: "3:30", CityID: "x", CityName: "X"},
		{Email: "a@b.c", Time: "03:30", CityID: "", CityName: ""},
		{Email: "", Time: "03:30", CityID: "x", CityName: "X"},
		{Email: "a@b.c", Time: "03:30", Recurrence: "hourly", CityID: "x", CityName: "X"},
	}
	for i, m := range bad {
		if _, err := svc.Create(&m); err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}
}

func TestWeekdaySkip(t *testing.T) {
	// 2026-12-19 = Sabtu
	mail := &fakeMailer{}
	svc, _, _ := newTest(t, time.Date(2026, 12, 19, 3, 30, 0, 0, jakarta()), &fakeFetcher{pt: sample()}, mail)
	m, _ := svc.List()
	_ = m
	r, _ := svc.Get(1)
	r.Recurrence = "weekdays"
	if _, err := svc.Update(r); err != nil {
		t.Fatal(err)
	}
	svc.RunDue(context.Background())
	if len(mail.sent) != 0 {
		t.Fatalf("weekday reminder should skip Saturday; sent=%d", len(mail.sent))
	}
}

func TestParseHHMM(t *testing.T) {
	if _, _, err := parseHHMM("03:30"); err != nil {
		t.Errorf("valid time rejected: %v", err)
	}
	for _, s := range []string{"3:30", "24:00", "03:60", "abc", ""} {
		if _, _, err := parseHHMM(s); err == nil {
			t.Errorf("invalid %q accepted", s)
		}
	}
}
