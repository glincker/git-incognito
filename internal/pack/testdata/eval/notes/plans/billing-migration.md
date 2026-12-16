# Billing migration plan

## Goal
Move invoice generation from the nightly cron job to an event driven worker.

## Steps
1. Add an invoice queue and a retry policy for failed charges.
2. Backfill historical invoices in batches of 500.
3. Switch the payment webhook to enqueue instead of charging inline.

## Risks
Double charging if the webhook retries before the worker acknowledges. Use an idempotency key per invoice.
