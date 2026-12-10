#!/bin/sh
set -eu
umask 077
script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
. "$script_dir/release-common.sh"

[ "$#" -eq 1 ] || { echo "Usage : update.sh v1.2.3" >&2; exit 1; }
require_root
config=/etc/supportops/supportops.env
db=/var/lib/supportops/supportops.db
attachments=/var/lib/supportops/attachments
unit=/etc/systemd/system/supportops.service
binary=/usr/local/bin/supportops
[ "$(sed -n 's/^DATABASE_PATH=//p' "$config")" = "$db" ] &&
  [ "$(sed -n 's/^ATTACHMENTS_PATH=//p' "$config")" = "$attachments" ] &&
  [ "$(sed -n 's/^APP_PORT=//p' "$config")" = 3000 ] || {
    echo "Installation personnalisée : suivre la procédure de mise à jour manuelle." >&2; exit 1;
}
recipient=$(sed -n 's/^BACKUP_RECIPIENT=//p' "$config")
[ -n "$recipient" ] || { echo "Configurer BACKUP_RECIPIENT pour la sauvegarde préalable." >&2; exit 1; }
prepare_release "$1"
previous=$(mktemp -d /var/lib/supportops-update.XXXXXX)
phase=backup
rollback() {
  result=$?
  trap - EXIT
  if [ "$result" -ne 0 ]; then
    case "$phase" in
      applied)
        systemctl stop supportops || exit "$result"
        install -m 0755 "$previous/supportops" "$binary" || exit "$result"
        install -m 0644 "$previous/supportops.service" "$unit" || exit "$result"
        for suffix in '' -wal -shm -journal; do
          if [ -f "$previous/db$suffix" ]; then
            cp -p "$previous/db$suffix" "$db$suffix" || exit "$result"
          else
            rm -f "$db$suffix"
          fi
        done
        systemctl daemon-reload && systemctl start supportops && wait_ready || {
          echo "Retour arrière incomplet. Copies conservées dans $previous." >&2; exit "$result"
        }
        ;;
      stopped) systemctl start supportops || exit "$result" ;;
    esac
  fi
  rm -rf "$previous" "$release_work"
  exit "$result"
}
trap rollback EXIT
cp -p "$binary" "$previous/supportops"
cp -p "$unit" "$previous/supportops.service"
systemctl stop supportops
phase=stopped
archive="/var/lib/supportops/backups/avant-$1-$(date -u +%Y%m%dT%H%M%SZ).tar.gz.age"
runuser -u supportops -- env DATABASE_PATH="$db" ATTACHMENTS_PATH="$attachments" BACKUP_RECIPIENT="$recipient" "$binary" backup "$archive"
for suffix in '' -wal -shm -journal; do
  if [ -f "$db$suffix" ]; then cp -p "$db$suffix" "$previous/db$suffix"; fi
done
phase=applied
install -m 0755 "$release_work/$release_binary" "$binary"
install -m 0644 "$release_work/supportops.service" "$unit"
systemctl daemon-reload
systemctl start supportops
wait_ready
