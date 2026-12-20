# API Contract — Prayer Reminder

Base: `http://127.0.0.1:8095/api` (default). JSON. Error: `{ "error": { "code": "...", "message": "..." } }`.

Auth (opsional): `Authorization: Bearer <APP_API_KEY>` bila `APP_API_KEY` diset.

## 1. Reminder

### POST /api/reminders
```json
{
  "title": "Jadwal sholat harian",
  "city_id": "58a2fc6ed39fd083f55d4182bf88826d",
  "city_name": "KOTA JAKARTA",
  "time": "05:00",
  "recurrence": "daily",
  "email": "azmibasyir@gmail.com"
}
```
→ `201 { "reminder": {...} }`

### GET /api/reminders
→ `200 { "items": [...], "total": 1 }`

### PATCH /api/reminders/{id}
Body parsial: `title`, `time`, `recurrence`, `email`, `enabled`.

### DELETE /api/reminders/{id}
→ `204`

### POST /api/reminders/{id}/send-now
Kirim sekarang (abaikan jadwal & `last_sent_date`).
→ `200 { "run_id": 1, "status": "success", "provider_used": "myquran", "ai_used": true }`

### GET /api/reminders/{id}/runs
→ `200 { "items": [ { "run_date": "2026-12-19", "status": "success", "provider_used": "myquran", "ai_used": true, "sent_at": "..." } ] }`

## 2. Jadwal (preview / debug)

### GET /api/prayers?city=jakarta&date=2026-12-19
`city` bisa nama (dicari lewat `/v3/sholat/kota/cari/{q}`) atau `city_id`.
→ `200`:
```json
{
  "city_id": "58a2fc6ed39fd083f55d4182bf88826d",
  "city_name": "KOTA JAKARTA",
  "date": "2026-12-19",
  "provider": "myquran",
  "times": {
    "imsak": "04:02", "subuh": "04:12", "terbit": "05:32", "dhuha": "06:01",
    "dzuhur": "11:53", "ashar": "15:19", "maghrib": "18:07", "isya": "19:23"
  }
}
```

## 3. Health

### GET /healthz
→ `200 { "status": "ok" }`

## Kode error

| Kode | HTTP | Kapan |
|---|---|---|
| `VALIDATION_ERROR` | 400 | `time` bukan HH:MM, recurrence salah, city tidak ditemukan |
| `UNAUTHORIZED` | 401 | API key salah (bila diset) |
| `NOT_FOUND` | 404 | reminder tidak ada |
| `PROVIDER_UNAVAILABLE` | 502 | semua provider jadwal gagal & tidak ada cache |
| `MAIL_FAILED` | 502 | SMTP gagal kirim |
| `INTERNAL` | 500 | error tak terduga |
