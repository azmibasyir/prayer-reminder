# Sequence Diagram — Prayer Reminder

## 1. Tick & kirim email (sukses)

```mermaid
sequenceDiagram
    autonumber
    participant S as Scheduler (ticker 60s)
    participant R as Reminder Runner
    participant DB as SQLite
    participant P as Prayer Provider (MyQuran)
    participant AI as AI Assistant
    participant M as SMTP

    S->>R: Tick()
    R->>DB: SELECT reminders enabled=1 AND time<=now AND last_sent_date<today
    DB-->>R: [reminder Jakarta 05:00]
    R->>DB: INSERT reminder_runs(reminder_id, run_date) ON CONFLICT ignore
    alt UNIQUE conflict
        R-->>S: skip (sudah dikirim hari ini)
    else baru
        R->>DB: SELECT prayer_cache(city_id, date)
        alt cache hit
            DB-->>R: jadwal
        else cache miss
            R->>P: GET /v3/sholat/jadwal/{city_id}/{date}
            P-->>R: imsak, subuh, terbit, dhuha, dzuhur, ashar, maghrib, isya
            R->>DB: INSERT prayer_cache
        end
        R->>AI: compose email (city, date, prayer times)
        AI-->>R: subject + body
        R->>M: SendMail(to=azmibasyir@gmail.com, subject, body)
        M-->>R: 250 OK
        R->>DB: UPDATE reminder_runs SET status='success', sent_at=now
        R->>DB: UPDATE reminders SET last_sent_date=today
    end
```

## 2. Provider gagal → fallback

```mermaid
sequenceDiagram
    autonumber
    participant R as Reminder Runner
    participant P as Prayer Provider
    participant AI as AI Assistant
    participant M as SMTP

    R->>P: GET jadwal
    P-->>R: timeout / 5xx
    R->>P: retry (Aladhan method=20)
    P-->>R: timeout / 5xx
    R->>R: pakai cache terakhir (kalau ada)
    alt tidak ada cache
        R->>AI: compose "jadwal belum tersedia" + catatan
        AI-->>R: subject + body (tanpa angka karangan)
    else cache ada
        R->>AI: compose dengan data cache (tandai "data terakhir")
    end
    R->>M: SendMail
    M-->>R: OK
    R->>R: run status = 'success' (catat provider_used=cache/fallback)
```

## 3. AI gagal → template statis

```mermaid
sequenceDiagram
    autonumber
    participant R as Reminder Runner
    participant AI as AI Assistant
    participant T as Template Renderer
    participant M as SMTP

    R->>AI: compose(city, date, times)
    AI-->>R: error (timeout / 5xx / invalid JSON)
    R->>T: RenderTemplate(city, date, times)
    T-->>R: subject + body (HTML/teks)
    R->>M: SendMail
```

## 4. Uji manual `send-now`

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant H as HTTP API
    participant R as Reminder Runner
    participant M as SMTP

    U->>H: POST /api/reminders/{id}/send-now
    H->>R: SendNow(reminderID, force=true)
    R->>R: ambil jadwal + AI (atau template)
    R->>M: SendMail
    M-->>R: OK
    R-->>H: {run_id, status:'success'}
    H-->>U: 200
```
