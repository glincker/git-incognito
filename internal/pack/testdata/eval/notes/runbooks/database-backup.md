# Database backup and restore

## Backups
Snapshots run hourly and are kept for thirty days. A weekly dump goes to cold storage.

## Restore drill
Restore the latest snapshot into a scratch instance and compare row counts. Do this each quarter.
