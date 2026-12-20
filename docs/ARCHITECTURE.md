# Arsitektur — Prayer Reminder

Service Go tunggal (binary) yang berjalan dengan ticker setiap menit. Saat sebuah reminder
jatuh tempo, ia mengambil jadwal sholat hari itu, meminta AI assistant menyusun email, dan
mengirimnya lewat SMTP.

## Komponen

```mermaid
flowchart TB
    subgraph Proc["prayer-remind (Go process)"]
        S["Scheduler<br/>ticker 60s"]
        R["Reminder Runner<br/>due check · idempotency"]
        P["Prayer Provider client<br/>MyQuran v3 · Aladhan"]
        A["AI Assistant adapter<br/>OpenAI/Anthropic-compatible"]
        M["Mailer<br/>net/smtp"]
        ST["Store<br/>SQLite"]
        H["HTTP API<br/>CRUD reminders · send-now · preview"]
    end

    Admin["Kamu / curl / UI"] --> H
    H --> ST
    S --> R
    R --> ST
    R --> P
    R --> A
    R --> M
    P --> MyQuran[("api.myquran.com")]
    P --> Aladhan[("api.aladhan.com")]
    A --> LLM[("LLM provider")]
    M --> GMail[("smtp.gmail.com")]
```

## Layer

| Layer | Folder | Tanggung jawab |
|---|---|---|
| HTTP | `internal/http` | routing, auth key, JSON, mapping error |
| Service | `internal/service` | due calculation, run logic, email compose, AI call, provider client |
| Store | `internal/store` | SQLite migrasi + repository |
| Model | `internal/model` | struct domain |
| Config | `internal/config` | env + validasi |
| Scheduler | `cmd/remind/main.go` | ticker + graceful shutdown |

## Keputusan inti

1. **Satu proses, satu binary.** Ticker 60 detik di dalam proses Go; tidak butuh cron,
   queue, Redis, atau worker terpisah. Cukup `go run`/systemd.
2. **Angka jadwal sholat dari provider, bukan dari LLM.** AI hanya narasi dan format.
   Ini mencegah hallucination waktu.
3. **Idempotency per hari.** `reminder_runs UNIQUE(reminder_id, run_date)` + `last_sent_date`.
   Kalau server restart atau ticker jalan dua kali, email tidak dikirim dobel.
4. **Cache jadwal** per `(city_id, date)` supaya provider tidak dipanggil berulang.
5. **Clock injection.** `now func() time.Time` di service → scheduler bisa diuji tanpa sleep.
6. **Provider fallback**: MyQuran → Aladhan (method 20, Kemenag) → pakai cache terakhir.
7. **SMTP via Gmail App Password** (paling simpel). Interface `Mailer` memudahkan ganti
   ke Resend/SES nanti.

## Alur tick

```mermaid
flowchart LR
    T[Tick 60s] --> Q[Query due reminders<br/>enabled=1 AND time<=now<br/>AND last_sent_date<today]
    Q -- kosong --> N[selesai]
    Q -- ada --> ID{reminder_runs<br/>run_date sudah ada?}
    ID -- ya --> N
    ID -- tidak --> PR[Ambil jadwal sholat<br/>cache → provider → fallback]
    PR --> AI[AI susun email]
    AI --> SM[Kirim SMTP]
    SM -- sukses --> REC[Insert run SUCCESS<br/>update last_sent_date]
    SM -- gagal --> ER[Insert run FAILED<br/>log + retry 2x]
    REC --> N
    ER --> N
```

## Keamanan

- Service bind `127.0.0.1`; API key opsional (single user).
- SMTP credential hanya dari env, tidak pernah di-log.
- AI provider key hanya dari env.
- Isi email tidak memuat data pribadi selain kota + jadwal.
- DB local SQLite, file `data/*.db` di `.gitignore`.
