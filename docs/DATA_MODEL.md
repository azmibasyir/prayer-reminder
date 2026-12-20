# Data Model — Prayer Reminder

SQLite. Semua waktu simpan UTC (atau string tanggal `YYYY-MM-DD`), TZ display `Asia/Jakarta`.

## ERD

```mermaid
erDiagram
    REMINDERS ||--o{ REMINDER_RUNS : "dijalankan hari ini"

    REMINDERS {
        INTEGER id PK
        TEXT user_id
        TEXT title
        TEXT city_id "MyQuran city id"
        TEXT city_name "KOTA JAKARTA"
        TEXT time "HH:MM Asia/Jakarta"
        TEXT recurrence "'daily' | 'weekdays' | 'none'"
        TEXT email "default azmibasyir@gmail.com"
        INTEGER enabled "0/1"
        TEXT last_sent_date "YYYY-MM-DD"
        TIMESTAMP created_at
        TIMESTAMP updated_at
    }

    REMINDER_RUNS {
        INTEGER id PK
        INTEGER reminder_id FK
        TEXT run_date "YYYY-MM-DD"
        TEXT status "'success' | 'failed' | 'skipped'"
        TEXT provider_used "myquran | aladhan | cache | ai"
        INTEGER ai_used "0/1"
        TEXT error
        TIMESTAMP sent_at
    }

    PRAYER_CACHE {
        TEXT city_id PK
        TEXT date PK
        TEXT imsak
        TEXT subuh
        TEXT terbit
        TEXT dhuha
        TEXT dzuhur
        TEXT ashar
        TEXT maghrib
        TEXT isya
        TIMESTAMP fetched_at
    }
```

## SQL

```sql
CREATE TABLE IF NOT EXISTS reminders (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id       TEXT NOT NULL DEFAULT 'owner',
  title         TEXT NOT NULL,
  city_id       TEXT NOT NULL,
  city_name     TEXT NOT NULL,
  time          TEXT NOT NULL,                 -- HH:MM
  recurrence    TEXT NOT NULL DEFAULT 'daily'
                CHECK (recurrence IN ('daily','weekdays','none')),
  email         TEXT NOT NULL DEFAULT 'azmibasyir@gmail.com',
  enabled       INTEGER NOT NULL DEFAULT 1,
  last_sent_date TEXT NOT NULL DEFAULT '',
  created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS reminder_runs (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  reminder_id   INTEGER NOT NULL REFERENCES reminders(id) ON DELETE CASCADE,
  run_date      TEXT NOT NULL,                 -- YYYY-MM-DD (TZ reminder)
  status        TEXT NOT NULL
                CHECK (status IN ('success','failed','skipped')),
  provider_used TEXT NOT NULL DEFAULT '',
  ai_used       INTEGER NOT NULL DEFAULT 0,
  error         TEXT NOT NULL DEFAULT '',
  sent_at       TIMESTAMP,
  UNIQUE (reminder_id, run_date)
);

CREATE TABLE IF NOT EXISTS prayer_cache (
  city_id    TEXT NOT NULL,
  date       TEXT NOT NULL,
  imsak      TEXT NOT NULL DEFAULT '',
  subuh      TEXT NOT NULL DEFAULT '',
  terbit     TEXT NOT NULL DEFAULT '',
  dhuha      TEXT NOT NULL DEFAULT '',
  dzuhur     TEXT NOT NULL DEFAULT '',
  ashar      TEXT NOT NULL DEFAULT '',
  maghrib    TEXT NOT NULL DEFAULT '',
  isya       TEXT NOT NULL DEFAULT '',
  fetched_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (city_id, date)
);
```

## Invarian

1. Satu reminder maksimal satu kali kirim sukses per `(reminder_id, run_date)` — UNIQUE.
2. `time` selalu `HH:MM` 24 jam, ditafsirkan di `APP_TIMEZONE`.
3. `recurrence` menghitung hari yang eligible: `daily` = semua, `weekdays` = Sen–Jum.
4. Cache invalid boleh dihapus kapan saja; provider di-fetch ulang.
5. Tanggal `run_date` ditentukan dari `now` di TZ reminder, bukan UTC.

## Data contoh (dari MyQuran, 2026-12-19, Kota Jakarta)

```json
{
  "imsak": "04:02", "subuh": "04:12", "terbit": "05:32", "dhuha": "06:01",
  "dzuhur": "11:53", "ashar": "15:19", "maghrib": "18:07", "isya": "19:23"
}
```
