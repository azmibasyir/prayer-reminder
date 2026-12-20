# Prayer Reminder — Project Plan

> Sisa ingatan: project ini adalah **project baru** (Go). Plan ini dibuat 2026-12-19.
> Ringkasan: reminder pribadi yang, saat jatuh waktu (mis. 05:00), **mencari jadwal sholat hari itu
> lewat AI assistant**, lalu **mengirim hasilnya ke email** (default `azmibasyir@gmail.com`).

## 1. Ide dalam satu kalimat

"Setiap hari pukul 05:00, carikan jadwal sholat hari ini untuk kotaku, lalu kirim ke email saya."

## 2. Pertanyaan yang kamu tanyakan: bisa pakai fitur reminder my-notes?

**Jawaban singkat: tidak, belum bisa untuk kebutuhan ini.** Fitur reminder di my-notes:

| Aspek | Reminder my-notes (`ai_reminders`) | Kebutuhan kita |
|---|---|---|
| Delivery | **In-app only** — banner, badge sidebar, digest ke chat AI | **Email** ke `azmibasyir@gmail.com` |
| Pemicu | tidak memanggil AI di latar belakang; digest dibentuk saat dibuka | **Saat jatuh tempo** (05:00) harus otomatis memanggil AI |
| Sifat | reminder terkait agent AI (owner-only), `recurrence none/daily/weekly/monthly` | harian, plus AI juga tentukan jadwal sholat |
| Email/SMTP | tidak ada (non-goal di docs `ai-assistant.md` §3: "Web Push, email, Telegram, atau SMS delivery. v1 reminders are in-app.") | wajib email |
| Backend | Rust (axum, SQLite) | kita mau Go, project terpisah |

Jadi my-notes reminder **bisa jadi referensi** (model `ai_reminders`, recurrence, status),
tapi **tidak cukup** karena tidak punya email delivery dan tidak menjalankan AI di latar
belakang. → Buat service Go baru yang berdiri sendiri.

## 3. Arsitektur

```
┌──────────────────┐    cron (tiap menit)     ┌─────────────────────────┐
│ Scheduler (Go)   │ ───────────────────────▶ │ Reminder Runner         │
│ ticker 60s       │                          │ 1. query due reminders  │
└──────────────────┘                          │ 2. resolve jadwal sholat│
                                              │ 3. render email         │
                                              │ 4. kirim SMTP           │
                                              │ 5. tandai sent + next   │
                                              └───────┬─────────────────┘
                                                      │
                        ┌─────────────────────────────┼──────────────────────┐
                        ▼                             ▼                      ▼
              ┌─────────────────┐        ┌──────────────────────┐   ┌──────────────┐
              │ AI Assistant    │        │ Prayer Times Provider│   │ SMTP         │
              │ (LLM, JSON out) │        │ MyQuran v3 / Aladhan │   │ (gmail/app   │
              │                 │        │                      │   │  password)   │
              └─────────────────┘        └──────────────────────┘   └──────────────┘
                        └──────────────────────┴──────────────────────┘
                                     PostgreSQL/SQLite (reminders, runs, cache)
```

**Dua mode pencarian jadwal (pilihan desain):**

- **Mode A — AI sebagai perantara (sesuai permintaanmu):** LLM menerima lokasi + tanggal,
  memanggil data jadwal sholat lewat **tool/web fetch** (atau kita kirim data mentah dari
  provider lalu AI merangkum & memformat). AI menghasilkan JSON terstruktur
  `{subuh, dzuhur, ashar, maghrib, isya}` + narasi email.
- **Mode B — Provider langsung (more reliable):** service query API jadwal sholat langsung
  (MyQuran v3 / Aladhan method 20 Kemenag), AI hanya **memoles/menulis narasi** email.

> Rekomendasi: **Mode B sebagai sumber angka, Mode A untuk narasi** — angka jadwal sholat
> harus deterministik (sumber jelas), AI jangan mengarang waktu. AI tetap "dipakai untuk
> mencari jadwal" dalam arti dia memilih kota/metode, memanggil provider, dan merangkum.
> Kalau provider gagal → fallback: AI susun email "jadwal tidak tersedia" + catatan.

**Provider data yang direkomendasikan (sudah dites hari ini):**
- **MyQuran v3** — `https://api.myquran.com/v3/sholat/kota/cari/jakarta` → id kota,
  lalu `https://api.myquran.com/v3/sholat/jadwal/{id}/YYYY-MM-DD` → `imsak, subuh, terbit,
  dhuha, dzuhur, ashar, maghrib, isya`. Label Indonesia, metode Kemenag. **Dites bekerja.**
- Alternatif: **Aladhan** `https://api.aladhan.com/v1/timingsByCity?city=Jakarta&country=Indonesia&method=20`
  (method 20 = Kementerian Agama RI). Dites: respons terkadang lambat; pakai cache.
- Referensi resmi (opsional): SI HAT Kemenag (butuh token/pendaftaran).

## 4. Data model (ringkas)

```
reminders
  id, user_id, title, city_id, city_name, time (HH:MM, Asia/Jakarta),
  recurrence ('daily' | 'weekdays' | 'none'), email (default azmibasyir@gmail.com),
  enabled, last_sent_date, created_at, updated_at

reminder_runs          -- audit & idempotency
  id, reminder_id, run_date (YYYY-MM-DD), status ('success'|'failed'|'skipped'),
  provider_used, ai_used, error, sent_at
  UNIQUE(reminder_id, run_date)      -- cegah kirim dobel sehari

prayer_cache           -- cache jadwal per (city_id, date)
  city_id, date, imsak, subuh, terbit, dhuha, dzuhur, ashar, maghrib, isya, fetched_at
```

Semua waktu disimpan UTC + `timezone` (default `Asia/Jakarta`), ditampilkan WIB.

## 5. Alur saat 05:00 (contoh)

```mermaid
sequenceDiagram
    participant S as Scheduler (ticker 60s)
    participant R as Reminder Runner
    participant DB as SQLite
    participant P as Prayer Provider (MyQuran)
    participant AI as AI Assistant (LLM)
    participant M as SMTP (Gmail)

    S->>R: tick
    R->>DB: SELECT reminders WHERE enabled AND time<=now AND last_sent_date<today
    R->>DB: cek reminder_runs (idempotency run_date)
    R->>P: GET jadwal{kota, tanggal}
    alt provider gagal
        P-->>R: error/timeout
        R->>AI: minta susun email "jadwal belum tersedia"
    else berhasil
        P-->>R: imsak, subuh, dzuhur, ashar, maghrib, isya
        R->>AI: rangkai email (kota, tanggal, jadwal, doa singkat)
        AI-->>R: subject + body (HTML/teks)
    end
    R->>M: kirim email ke azmibasyir@gmail.com
    M-->>R: OK
    R->>DB: INSERT reminder_runs(success, sent_at)
    R->>DB: UPDATE reminder SET last_sent_date=today
```

## 6. API (service Go) — ringkas

| Method | Path | Fungsi |
|---|---|---|
| POST | `/api/reminders` | buat reminder (`city`, `time`, `email`, `recurrence`) |
| GET | `/api/reminders` | list |
| PATCH | `/api/reminders/{id}` | ubah / enable / disable |
| DELETE | `/api/reminders/{id}` | hapus |
| POST | `/api/reminders/{id}/send-now` | uji kirim sekarang |
| GET | `/api/reminders/{id}/runs` | riwayat pengiriman |
| GET | `/api/prayers?city=jakarta&date=2026-12-19` | preview jadwal (untuk UI/debug) |
| GET | `/healthz` | health |

Auth: single-user service (kamu) — API key sederhana di header `Authorization: Bearer <APP_API_KEY>`,
atau bind localhost saja (default `127.0.0.1:8095`).

## 7. Runtime & konfigurasi

```env
APP_ADDR=127.0.0.1:8095
APP_DB=data/prayer.db
APP_TIMEZONE=Asia/Jakarta
DEFAULT_EMAIL=azmibasyir@gmail.com

# Provider jadwal sholat
PRAYER_PROVIDER=myquran            # myquran | aladhan
PRAYER_CITY_ID=58a2fc6e...        # opsional; kalau kosong resolve dari nama kota

# AI
AI_ENABLED=true
AI_PROVIDER=openai|anthropic|custom
AI_BASE_URL=...
AI_API_KEY=...
AI_MODEL=...
AI_MODE=narration                  # narration | agent (AI panggil provider sebagai tool)

# SMTP email
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USER=...
SMTP_PASS=...                      # app password (bukan password akun)
SMTP_FROM="Prayer Reminder <...>"
SMTP_TO=azmibasyir@gmail.com
```

## 8. Fase eksekusi

### Fase 1 — Kerangka Go (1–2 hari)
- [ ] `go mod init prayer-reminder`, struktur `cmd/remind/main.go`, `internal/{config,model,store,service,http}`
- [ ] SQLite (WAL) + migrasi 3 tabel + index
- [ ] CRUD reminder + `GET /healthz` + auth key sederhana
- [ ] Scheduler ticker 60 detik + query `due` (idempoten per `run_date`)

### Fase 2 — Jadwal sholat & email (2–3 hari)
- [ ] Provider client MyQuran v3 (+ Aladhan fallback) + cache harian per `(city,date)`
- [ ] Email renderer (HTML sederhana: kota, tanggal, jadwal) + SMTP sender (gmail app password)
- [ ] `reminder_runs` audit + `last_sent_date`; retry 2x + timeout
- [ ] `POST /send-now` untuk uji tanpa menunggu jam

### Fase 3 — AI assistant (2 hari)
- [ ] Adapter LLM (OpenAI/Anthropic compatible) untuk menulis narasi email dan (opsional) memilih kota/metode
- [ ] Kontrak output JSON ketat + validasi; angka jadwal tetap dari provider
- [ ] Fallback: AI gagal → kirim template statis

### Fase 4 — Hardening & ops (1–2 hari)
- [ ] Unit test: next-run calculation, idempotency `run_date`, provider parsing
- [ ] Handler test (httptest) + `-race`
- [ ] Docker-compose / systemd unit + `.env.example` + README run
- [ ] Log terstruktur, health, metrics ringan (opsional)

## 9. Testing strategy

- **Unit**: `NextRun(reminder, now)` (daily/weekdays/time), idempotency `(reminder_id, run_date)`,
  parsing MyQuran JSON (contoh nyata: `subuh 04:12, dzuhur 11:53, ashar 15:19, maghrib 18:07, isya 19:23`).
- **Integration**: httptest CRUD, fake SMTP (`smtp` test server / interface `Mailer`),
  fake LLM provider.
- **Clock injection**: `now func() time.Time` agar scheduler bisa diuji tanpa `sleep`.
- **Race**: jalankan `go test ./... -race`; ticker dan runner tidak boleh kirim dobel.

## 10. Risiko & keputusan

- **Gmail app password**: butuh 2FA + App Password; jangan pakai password akun.
- **Provider publik** (MyQuran/Aladhan): bisa down / rate limit → cache + fallback + pesan.
- **AI mengarang angka**: dicegah — angka berasal dari provider, AI hanya narasi/format.
- **Kirim dobel**: dicegah `UNIQUE(reminder_id, run_date)` + `last_sent_date`.
- **Zona waktu**: simpan UTC, konversi `Asia/Jakarta`; `due_date` dihitung di TZ reminder.
- **Email masuk spam**: kirim dari Gmail dengan SPF/DKIM (Gmail app password cukup), rate kecil.
- **Fitur "reminder" my-notes**: tidak dipakai, tapi tabel `reminders` kita meniru bentuknya
  (recurrence, enabled) supaya nanti mudah digabung kalau my-notes mau memberi email.

## 11. Struktur folder (rencana)

```
prayer-reminder/
├── README.md                  ← plan ini
├── docs/
│   ├── ARCHITECTURE.md        ← komponen, alur, provider, keamanan
│   ├── DATA_MODEL.md          ← ERD + SQL + invarian
│   ├── SEQUENCE.md            ← sequence diagram (tick, kirim, AI, fallback)
│   └── API.md                 ← kontrak endpoint + contoh
├── cmd/remind/main.go
├── internal/config|model|store|service|http/...
├── data/                      (sqlite, gitignored)
└── .env.example
```

## 12. Keputusan final (direspons 2026-12-19)

1. **Kota: tetap Jakarta saja** — tidak ada city picker; `city_id`/`city_name` hardcode default
   Jakarta (dari MyQuran v3, id `58a2fc6ed39fd083f55d4182bf88826d`), bisa override via config.
2. **Jam reminder: 03:30 WIB** (sebelum Subuh) — default `time = "03:30"`, TZ `Asia/Jakarta`.
3. **Manual trigger**: ada endpoint `POST /api/reminders/{id}/send-now` dan **juga** bisa langsung
   tes tanpa menunggu jam (untuk testing email + AI + provider). Tersedia juga `GET /api/prayers`.
4. **AI**: pakai **provider yang bisa di-config** lewat env (`AI_BASE_URL`, `AI_API_KEY`, `AI_MODEL`,
   `AI_PROVIDER` untuk OpenAI/Anthropic-compatible). AI dipakai untuk narasi email; angka jadwal
   tetap dari provider jadwal (MyQuran/Aladhan). Kalau AI tidak diset/gagal → template statis.
5. Format email: HTML + fallback teks (default).
6. Email pengirim: `SMTP_FROM` dari env (default Gmail app password).
7. AI mode: narasi saja (Mode B); angka jadwal dari provider.

## 13. Keputusan yang direkomendasikan (sudah disetujui)

## 13. Keputusan yang aku rekomendasikan

| # | Pertanyaan | Rekomendasi |
|---|---|---|
| 1 | Bahasa backend | **Go 1.23** (kamu setuju; cepat, single binary, cron sederhana) |
| 2 | DB | **SQLite** (satu user, file tunggal, WAL) |
| 3 | Provider jadwal | **MyQuran v3** (data Indonesia/Kemenag, sudah dites) + Aladhan fallback — kota Jakarta tetap |
| 4 | AI | adapter OpenAI/Anthropic-compatible via env, **narasi saja**, angka dari provider |
| 5 | Email | **net/smtp + Gmail App Password** (paling sederhana; bisa upgrade SES/Resend) |
| 6 | Scheduler | ticker 60s di proses Go yang sama (tanpa cron/celery) — 1 binary |
| 7 | Lokasi project | `/Users/azmibasyir/workspace/project/prayer-reminder/` |

## 14. Cara run & testing manual

```bash
cd /Users/azmibasyir/workspace/project/prayer-reminder
cp .env.example .env        # isi SMTP_USER / SMTP_PASS (Gmail App Password)
go run ./cmd/remind
# default: http://127.0.0.1:8095
```

Endpoint untuk testing (tanpa tunggu jam):

```bash
# cek jadwal (live dari MyQuran/Aladhan)
curl -s "http://127.0.0.1:8095/api/prayers?date=2026-12-19"

# buat reminder (default Jakarta, 03:30, azmibasyir@gmail.com)
curl -s -X POST http://127.0.0.1:8095/api/reminders -H 'Content-Type: application/json' -d '{}'

# kirim sekarang untuk testing (abaikan jadwal & idempotency)
curl -s -X POST http://127.0.0.1:8095/api/reminders/1/send-now

# lihat riwayat run
curl -s http://127.0.0.1:8095/api/reminders/1/runs
```

Env yang relevan: `AI_ENABLED=true`, `AI_BASE_URL`, `AI_API_KEY`, `AI_MODEL`,
`SMTP_USER`, `SMTP_PASS`, `SMTP_FROM`. Kalau AI tidak diset, email pakai template statis.

## 15. Status eksekusi

- [x] **Fase 1** — Go module, config (Jakarta/03:30 default), SQLite migrasi, CRUD reminder,
      scheduler ticker, router + auth API key.
- [x] **Fase 2** — Provider MyQuran v3 + Aladhan fallback, cache harian, template email,
      SMTP mailer (Gmail App Password), `reminder_runs` idempotency, `send-now`.
- [ ] **Fase 3** — AI composer OpenAI-compatible (sudah ada `internal/service/ai.go`; belum
      dites dengan provider nyata).
- [ ] **Fase 4** — systemd/Docker, observability.

## 16. Run & test (English quick guide)

**1. Fix the SMTP credentials in `.env`:**

```
SMTP_USER=your-gmail@gmail.com
SMTP_PASS=your-16-character-app-password   # NOT your normal Gmail password
SMTP_FROM="Prayer Reminder <your-gmail@gmail.com>"
```

Create an App Password at: https://myaccount.google.com/apppasswords
(requires 2-Step Verification turned on). Paste the 16-character password **without spaces**.

**2. Build and run locally:**

```bash
cd prayer-reminder
make run            # builds bin/remind and starts it on http://127.0.0.1:8095
```

**3. Test the API:**

```bash
# health
curl -s http://127.0.0.1:8095/healthz

# prayer times (live from MyQuran / Aladhan)
curl -s "http://127.0.0.1:8095/api/prayers?date=2026-12-19"

# create a reminder (defaults: Jakarta, 03:30, azmibasyir@gmail.com)
curl -s -X POST http://127.0.0.1:8095/api/reminders -H 'Content-Type: application/json' -d '{}'

# send it right now (for testing — ignores schedule & idempotency)
curl -s -X POST http://127.0.0.1:8095/api/reminders/1/send-now

# see the run history (status: success | failed)
curl -s http://127.0.0.1:8095/api/reminders/1/runs
```

If `send-now` returns `MAIL_FAILED`, check the SMTP_USER / SMTP_PASS pair.
If you want AI narration, set `AI_ENABLED=true` and the `AI_*` variables in `.env`.

## 17. Deploy ke VPS (GitHub)

**Repo:** https://github.com/azmibasyir/prayer-reminder

### 1. Build binary Linux (dari Mac, sekali saja)

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dist/remind-linux-amd64 ./cmd/remind
```

> Atau pakai release otomatis: push tag `v1.0.0` → GitHub Actions build `remind-linux-amd64` & `arm64`
> dan upload ke Releases.

### 2. Kirim ke VPS & install

```bash
# dari Mac — copy binary + unit + .env
scp dist/remind-linux-amd64 root@IP_VPS:/opt/prayer-reminder/bin/remind
scp .env root@IP_VPS:/opt/prayer-reminder/.env
scp deploy/prayer-reminder.service root@IP_VPS:/etc/systemd/system/

# di VPS
ssh root@IP_VPS
chmod +x /opt/prayer-reminder/bin/remind
chown -R prayer:prayer /opt/prayer-reminder 2>/dev/null || (useradd --system prayer && chown -R prayer:prayer /opt/prayer-reminder)
chmod 600 /opt/prayer-reminder/.env
systemctl daemon-reload
systemctl enable --now prayer-reminder
systemctl status prayer-reminder
```

### 3. Verifikasi di VPS

```bash
curl -s http://127.0.0.1:8095/healthz
journalctl -u prayer-reminder -f
# test manual kirim:
curl -s -X POST http://127.0.0.1:8095/api/reminders/1/send-now
```

### Catatan
- `.env` **tidak** ikut ke GitHub (sudah di `.gitignore`). Copy manual ke VPS.
- Service bind `127.0.0.1:8095` — jangan dibuka ke internet. Kalau perlu akses luar, pakai SSH tunnel atau reverse proxy + API key (`APP_API_KEY`).
- DB ada di `/opt/prayer-reminder/data/prayer.db` (SQLite).
- Timezone: `APP_TIMEZONE=Asia/Jakarta`, reminder `03:30` WIB.
- VPS yang disarankan: Ubuntu 22.04/24.04, minimal 256MB RAM.
