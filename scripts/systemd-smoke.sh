#!/bin/sh
set -eu
binary=${1:?Indiquer le chemin du binaire SupportOps vérifié}
[ "$(ps -p 1 -o comm=)" = systemd ] || { echo "Une machine de test démarrée avec systemd est requise." >&2; exit 1; }
for path in /usr/local/bin/supportops /etc/systemd/system/supportops.service /etc/supportops /var/lib/supportops; do
  [ ! -e "$path" ] || { echo "Installation existante : test refusé." >&2; exit 1; }
done
if getent passwd supportops >/dev/null || getent group supportops >/dev/null; then
  echo "Le compte de test existe déjà." >&2
  exit 1
fi

work=$(mktemp -d)
cleanup() {
  result=$?
  trap - EXIT
  if [ "$result" -ne 0 ]; then sudo journalctl -u supportops.service -n 40 --no-pager || true; fi
  sudo systemctl stop supportops.service >/dev/null 2>&1 || true
  sudo rm -f /etc/systemd/system/supportops.service /usr/local/bin/supportops
  sudo systemctl daemon-reload || true
  sudo rm -rf /etc/supportops /var/lib/supportops
  sudo userdel supportops >/dev/null 2>&1 || true
  if getent group supportops >/dev/null; then sudo groupdel supportops; fi
  rm -rf "$work"
  exit "$result"
}
trap cleanup EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

sudo useradd --system --user-group --home-dir /var/lib/supportops --shell /usr/sbin/nologin supportops
sudo install -m 0755 "$binary" /usr/local/bin/supportops
sudo install -d -m 0750 -o root -g supportops /etc/supportops
umask 077
openssl rand -base64 32 > "$work/totp.key"
sudo install -m 0640 -o root -g supportops "$work/totp.key" /etc/supportops/totp.key
cat > "$work/supportops.env" <<'ENV'
APP_ENV=production
APP_HOST=127.0.0.1
APP_PORT=3307
APP_ADMIN_HOST=admin.example.test
DATABASE_PATH=/var/lib/supportops/supportops.db
TOTP_KEY_FILE=/etc/supportops/totp.key
ENV
sudo install -m 0640 -o root -g supportops "$work/supportops.env" /etc/supportops/supportops.env
sudo install -m 0644 deployments/systemd/supportops.service /etc/systemd/system/supportops.service
sudo systemd-analyze verify /etc/systemd/system/supportops.service
sudo systemctl daemon-reload

wait_ready() {
  attempt=0
  until APP_PORT=3307 /usr/local/bin/supportops healthcheck; do
    attempt=$((attempt + 1))
    [ "$attempt" -lt 15 ] || return 1
    sleep 1
  done
}

sudo systemctl start supportops.service
wait_ready
sudo systemctl stop supportops.service
test "$(systemctl show supportops.service --property=Result --value)" = success
sudo systemctl start supportops.service
wait_ready
sudo test -s /var/lib/supportops/supportops.db
test "$(systemctl show supportops.service --property=User --value)" = supportops
echo "systemd : unité durcie, stockage persistant et redémarrage validés."
