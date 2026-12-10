#!/bin/sh
set -eu
script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
. "$script_dir/release-common.sh"
require_root
systemctl disable --now supportops
rm -f /etc/systemd/system/supportops.service /usr/local/bin/supportops
systemctl daemon-reload
echo "Programme retiré. Les données, la configuration et le compte système sont conservés."
