#!/bin/sh
# Saves the database to a compressed file and checks that the file can be read back.
#
#   DATABASE_URL=... BACKUP_DIR=/backups KEEP_DAYS=30 ./backup.sh
#
# Run it daily, for example from cron, and copy BACKUP_DIR to another machine: a backup on
# the same disk does not survive the loss of that disk. On k3s a CronJob
# does the same job every night.
set -eu
: "${DATABASE_URL:?}" "${BACKUP_DIR:?}"
umask 077
mkdir -p "$BACKUP_DIR"
file="$BACKUP_DIR/simo-$(date -u +%Y%m%dT%H%M%SZ).dump"

# A failed dump keeps the .partial name, so it is never taken for a good backup.
pg_dump --format=custom --no-owner --no-privileges --file="$file.partial" "$DATABASE_URL"
pg_restore --list "$file.partial" >/dev/null
mv "$file.partial" "$file"
find "$BACKUP_DIR" -name 'simo-*.dump' -mtime +"${KEEP_DAYS:-30}" -delete
echo "saved $file"
