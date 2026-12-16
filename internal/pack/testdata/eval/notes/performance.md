# Performance notes

## Slow dashboard
The dashboard query scans the events table. Add a composite index on account and day.

## Caching
Cache the rendered chart data for sixty seconds. Invalidate on write.
