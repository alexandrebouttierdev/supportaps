#!/bin/sh
set -eu
image=${1:?Indiquer une image Docker SupportOps locale}
name="supportops-validation-$$"
volume="$name-state"
work=$(mktemp -d)
cleanup() {
  docker rm -f "$name" >/dev/null 2>&1 || true
  docker volume rm "$volume" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

mkdir -m 0700 "$work/state"
umask 077
openssl rand -base64 32 > "$work/state/totp.key"
docker volume create "$volume" >/dev/null
docker create --name "$name" --network none --read-only --cap-drop ALL \
  --security-opt no-new-privileges \
  --mount "type=volume,source=$volume,target=/var/lib/supportops" \
  -e APP_ENV=production -e APP_ADMIN_HOST=admin.example.test \
  -e DATABASE_PATH=/var/lib/supportops/state/supportops.db \
  -e TOTP_KEY_FILE=/var/lib/supportops/state/totp.key "$image" >/dev/null

tar --owner=65532 --group=65532 --numeric-owner -C "$work" -cf - state |
  docker cp -a - "$name:/var/lib/supportops/"

wait_ready() {
  attempt=0
  until docker exec "$name" supportops healthcheck; do
    attempt=$((attempt + 1))
    if [ "$attempt" -ge 15 ]; then docker logs "$name" >&2; return 1; fi
    sleep 1
  done
}

docker start "$name" >/dev/null
wait_ready
docker stop --time 10 "$name" >/dev/null
test "$(docker inspect --format '{{.State.ExitCode}}' "$name")" = 0
docker start "$name" >/dev/null
wait_ready
docker cp "$name:/var/lib/supportops/state/supportops.db" "$work/database.db"
test -s "$work/database.db"
echo "Production : démarrage, migrations, arrêt gracieux et redémarrage validés."
