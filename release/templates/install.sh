#!/bin/sh
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" -eq 0 ] || { echo 'Please run: sudo ./install.sh'; exit 1; }
[ "$(uname -m)" = "@MACHINE@" ] || { echo 'Wrong CPU architecture for this package'; exit 1; }
if [ -e /opt/volunteer/current ] || [ -e /etc/systemd/system/volunteer.service ] || [ -e /var/lib/volunteer/memos_prod.db ]; then
  echo 'Existing installation detected. Follow the upgrade instructions instead.'
  exit 1
fi
if ! id volunteer >/dev/null 2>&1; then useradd --system --home-dir /var/lib/volunteer --shell /usr/sbin/nologin volunteer; fi
install -d -o volunteer -g volunteer -m 0750 /var/lib/volunteer
install -d -m 0755 /opt/volunteer/releases/@VERSION@
install -d -m 0750 /etc/volunteer
install -m 0755 volunteer-linux-@ARCH@ /opt/volunteer/releases/@VERSION@/volunteer-linux-@ARCH@
ln -s /opt/volunteer/releases/@VERSION@ /opt/volunteer/current
install -m 0644 volunteer.service /etc/systemd/system/volunteer.service
chown -R volunteer:volunteer /opt/volunteer/releases
systemctl daemon-reload
systemctl enable --now volunteer
printf 'Service installed. Verify: curl --fail http://127.0.0.1:8081/healthz\n'
