#!/usr/bin/env bash
# Install prayer-reminder di VPS (Ubuntu/Debian).
# Jalankan sebagai root: sudo bash deploy/install-vps.sh
set -euo pipefail

APP_DIR=/opt/prayer-reminder
SERVICE=prayer-reminder
BIN_URL="https://github.com/azmibasyir/prayer-reminder/releases/latest/download/remind-linux-amd64"

echo "==> Buat user sistem 'prayer' (jika belum ada)"
id -u prayer >/dev/null 2>&1 || useradd --system --home-dir "$APP_DIR" --shell /usr/sbin/nologin prayer

echo "==> Siapkan $APP_DIR"
mkdir -p "$APP_DIR/bin" "$APP_DIR/data"
chown -R prayer:prayer "$APP_DIR"

echo "==> Ambil binary release (linux-amd64)"
# Kalau URL release belum ada, kamu bisa salin binary manual: scp bin/remind-linux-amd64 root@vps:/opt/prayer-reminder/bin/remind
if curl -fsSL -o "$APP_DIR/bin/remind" "$BIN_URL"; then
  chmod +x "$APP_DIR/bin/remind"
else
  echo "!! Gagal download $BIN_URL — salin binary manual ke $APP_DIR/bin/remind"
fi

if [ ! -f "$APP_DIR/.env" ]; then
  echo "!! $APP_DIR/.env belum ada."
  echo "   Salin dari .env.example lalu isi SMTP_USER/SMTP_PASS/AI_API_KEY:"
  echo "   scp .env root@vps:$APP_DIR/.env && chown prayer:prayer $APP_DIR/.env && chmod 600 $APP_DIR/.env"
fi

echo "==> Pasang systemd unit"
install -m 644 deploy/prayer-reminder.service /etc/systemd/system/${SERVICE}.service
systemctl daemon-reload
systemctl enable --now ${SERVICE}

echo "==> Status"
systemctl --no-pager --full status ${SERVICE} | head -20
echo
echo "Selesai. Health: curl -s http://127.0.0.1:8095/healthz"
echo "Log:   journalctl -u ${SERVICE} -f"
