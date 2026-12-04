# volunteerbackup

Creates and validates full school data archives using the SQLite online-backup
contract and referenced proof/task files. It excludes application binaries,
configuration files outside the database, other backups and temporary uploads.

The transport must serialize backup/restore/update operations and quiesce school
requests while `Create` or `Restore` accesses live data. Restore verifies a staging
copy, creates a safety backup, swaps managed files, restores the database, then
runs the supplied finalizer. Failure restores the previous files and database.

Automatic retention only removes automatic backups. Manual, pre-update and
pre-restore safety backups require explicit administrator deletion.
