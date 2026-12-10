#!/bin/sh
set -eu
umask 077
script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
. "$script_dir/release-common.sh"

[ "$#" -eq 2 ] || { echo "Usage : install.sh v1.2.3 support-admin.example.org" >&2; exit 1; }
require_root
printf '%s\n' "$2" | grep -Eq '^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$'
[ ! -e /usr/local/bin/supportops ] && [ ! -e /etc/supportops/supportops.env ] || {
  echo "Installation existante. Utiliser update.sh." >&2; exit 1;
}
command -v openssl >/dev/null
prepare_release "$1"
if ! id supportops >/dev/null 2>&1; then
  useradd --system --home-dir /var/lib/supportops --shell /usr/sbin/nologin supportops
fi
install -d -o root -g supportops -m 0750 /etc/supportops
install -d -o supportops -g supportops -m 0700 /var/lib/supportops /var/lib/supportops/attachments /var/lib/supportops/backups
if [ ! -e /etc/supportops/totp-key ]; then
  openssl rand -base64 32 > "$release_work/totp-key"
  install -o root -g supportops -m 0640 "$release_work/totp-key" /etc/supportops/totp-key
fi
cat > "$release_work/supportops.env" <<CONFIG
APP_ENV=production
APP_HOST=127.0.0.1
APP_PORT=3000
APP_ADMIN_HOST=$2
DATABASE_PATH=/var/lib/supportops/supportops.db
ATTACHMENTS_PATH=/var/lib/supportops/attachments
BACKUPS_PATH=/var/lib/supportops/backups
TOTP_KEY_FILE=/etc/supportops/totp-key
CONFIG
install -o root -g supportops -m 0640 "$release_work/supportops.env" /etc/supportops/supportops.env
install -m 0755 "$release_work/$release_binary" /usr/local/bin/supportops
install -m 0644 "$release_work/supportops.service" /etc/systemd/system/supportops.service
systemctl daemon-reload
systemctl enable --now supportops
wait_ready
systemctl --no-pager status supportops
