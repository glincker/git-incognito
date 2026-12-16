# API design notes

## Pagination
Use cursor pagination for lists. Offsets get slow on large tables.

## Errors
Return a stable error code and a human message. Never leak stack traces.

## Versioning
Version in the path. Deprecate with a sunset header and two release notice.
