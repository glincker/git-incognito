# Deploy runbook

## Before deploying
Check that the migration lock is free and that the staging smoke test passed.

## Deploy
Run the release script, wait for the health check, then shift ten percent of traffic.

## Rollback
If the error rate doubles, shift traffic back and revert the release tag. Restore the database only as a last resort.
