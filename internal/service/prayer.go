package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"prayer-reminder/internal/model"
)

// PrayerFetcher mengambil jadwal sholat dari provider.
type PrayerFetcher interface {
	Fetch(ctx context.Context, cityID, cityName, date string) (*model.PrayerTimes, error)
}

// MyQuranFetcher memanggil api.myquran.com v3.
type MyQuranFetcher struct{ client *http.Client }

func NewMyQuranFetcher() *MyQuranFetcher {
	return &MyQuranFetcher{client: &http.Client{Timeout: 12 * time.Second}}
}

// MyQuran v3 response:
// {"status":true,"data":{"id":"...","kabko":"KOTA JAKARTA","prov":"...",
//
//	"jadwal":{"2026-12-19":{"tanggal":"...","imsak":"04:02","subuh":"04:12",...}}}}
type myQuranResp struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		ID     string                `json:"id"`
		KabKo  string                `json:"kabko"`
		Jadwal map[string]myQuranDay `json:"jadwal"`
	} `json:"data"`
}

type myQuranDay struct {
	Tanggal string `json:"tanggal"`
	Imsak   string `json:"imsak"`
	Subuh   string `json:"subuh"`
	Terbit  string `json:"terbit"`
	Dhuha   string `json:"dhuha"`
	Dzuhur  string `json:"dzuhur"`
	Ashar   string `json:"ashar"`
	Maghrib string `json:"maghrib"`
	Isya    string `json:"isya"`
}

func (f *MyQuranFetcher) Fetch(ctx context.Context, cityID, cityName, date string) (*model.PrayerTimes, error) {
	u := fmt.Sprintf("https://api.myquran.com/v3/sholat/jadwal/%s/%s", cityID, date)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("myquran: status %d", resp.StatusCode)
	}
	var r myQuranResp
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("myquran: parse: %w", err)
	}
	if !r.Status {
		return nil, fmt.Errorf("myquran: %s", r.Message)
	}
	day, ok := r.Data.Jadwal[date]
	if !ok {
		return nil, fmt.Errorf("myquran: tanggal %s tidak ada", date)
	}
	name := cityName
	if name == "" {
		name = r.Data.KabKo
	}
	return &model.PrayerTimes{
		CityID: cityID, CityName: name, Date: date, Provider: "myquran",
		Imsak: day.Imsak, Subuh: day.Subuh, Terbit: day.Terbit, Dhuha: day.Dhuha,
		Dzuhur: day.Dzuhur, Ashar: day.Ashar, Maghrib: day.Maghrib, Isya: day.Isya,
	}, nil
}

// AladhanFetcher memakai api.aladhan.com method 20 (Kementerian Agama RI).
type AladhanFetcher struct{ client *http.Client }

func NewAladhanFetcher() *AladhanFetcher {
	return &AladhanFetcher{client: &http.Client{Timeout: 12 * time.Second}}
}

func (f *AladhanFetcher) Fetch(ctx context.Context, cityID, cityName, date string) (*model.PrayerTimes, error) {
	// Aladhan pakai city/country & tanggal DD-MM-YYYY.
	dd, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("city", "Jakarta")
	q.Set("country", "Indonesia")
	q.Set("method", "20")
	u := fmt.Sprintf("https://api.aladhan.com/v1/timingsByCity/%s?%s", dd.Format("02-01-2006"), q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("aladhan: status %d", resp.StatusCode)
	}
	var r struct {
		Data struct {
			Timings map[string]string `json:"timings"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	t := r.Data.Timings
	if t["Fajr"] == "" {
		return nil, fmt.Errorf("aladhan: timings kosong")
	}
	hm := func(s string) string {
		if len(s) >= 5 {
			return s[:5]
		}
		return s
	}
	return &model.PrayerTimes{
		CityID: cityID, CityName: cityName, Date: date, Provider: "aladhan",
		Imsak: hm(t["Imsak"]), Subuh: hm(t["Fajr"]), Terbit: hm(t["Sunrise"]), Dhuha: hm(t["Dhuha"]),
		Dzuhur: hm(t["Dhuhr"]), Ashar: hm(t["Asr"]), Maghrib: hm(t["Maghrib"]), Isya: hm(t["Isha"]),
	}, nil
}

// ChainFetcher mencoba fetcher berurutan.
type ChainFetcher struct{ fetchers []PrayerFetcher }

func NewChainFetcher(fs ...PrayerFetcher) *ChainFetcher { return &ChainFetcher{fetchers: fs} }

func (c *ChainFetcher) Fetch(ctx context.Context, cityID, cityName, date string) (*model.PrayerTimes, error) {
	var lastErr error
	for _, f := range c.fetchers {
		if pt, err := f.Fetch(ctx, cityID, cityName, date); err == nil {
			return pt, nil
		} else {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("tidak ada provider")
	}
	return nil, lastErr
}

// trimTime untuk keamanan nilai jam "HH:MM".
func trimTime(s string) string { return strings.TrimSpace(s) }
