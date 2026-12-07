# Synthetic reception API

All routes are served from the loopback demo origin. JSON responses are not cached. Writes require `Content-Type: application/json` (charset parameters are supported), at most 4096 bytes, with no unknown fields or trailing objects. Error responses contain an `error` string. Requests from foreign browser origins or foreign Host values are refused by the demo boundary. This is not a production authentication API.

## Patients and queue

- `GET /api/patients?code=0042`: exact optional four digit code; without code, the latest 100 synthetic aliases.
- `POST /api/patients` with `{ "code": "0042" }`: creates `{ "id": 1, "alias": "Demo Patient 0042" }` with status 201. Duplicate codes return 409. After an uncertain registration, find the code before retrying.
- `GET /api/appointments?date=2030-02-01`: chronological appointments within that date in Asia/Kolkata. Entries contain `id`, synthetic `alias`, `service`, RFC3339 `startsAt`, and `status`.
- `PATCH /api/appointments/1` with `{ "status": "checked_in" }`: scheduled → checked_in or cancelled; checked_in → handed_off. Invalid action is 400; an unavailable prior state returns 409. Refresh after an uncertain status change rather than assuming it failed. The event and update are atomic.

## Availability

`GET /api/availability?date=2030-02-01&service=general&patientId=1`

Returns 20 entries from 08:00 through 17:30 IST, each with `localTime` and `available`. Blocked entries also include `reason`: `Service fully booked` or `Patient already booked`. `patientId` is optional; when provided it must identify an existing patient. Dates and service values are validated. Services are `general` and `follow-up`.

Availability is a snapshot, not a hold or reservation. Another caller can book before submission. PostgreSQL prevents conflicting active service/time and patient/time reservations, and a race returns 409. Cancelled appointments release capacity; handed-off appointments retain their historical slot.

## Retry-safe booking

`POST /api/appointments` with `{ "patientId": 1, "service": "general", "localTime": "2030-02-01T09:00" }` and `Idempotency-Key: <unique intent key>`.

The key contains 1–128 ASCII letters, digits, underscores or hyphens. A new successful booking returns 201 and `{ "id": 1 }`. An identical keyed retry returns 200 with the original ID. Reusing a key with different patient/service/time details returns 409. Simultaneous retries commit one appointment, one initial event and one saved request. The transaction retains its key after cancellation: replay returns the original appointment ID and does not reserve capacity again. A successful replay confirms the original request; read the queue for current appointment status.

Keys remain optional for compatibility, but clients that need safe retries must supply one. Generate a new key for a genuinely new intent. Keep the same key and exact payload after network failure or an ambiguous server failure. Do not retry with a fresh key to discover the old result. Current UI recovery retains the key while the page remains open; recovery across page/browser closure is not implemented. Request keys are not credentials and the single-facility demo has no staff/tenant scope.

## History

`GET /api/appointments/1/events` returns `id`, `status`, and RFC3339 `recordedAt`, ordered by event ID. An unknown appointment returns 404 and a malformed ID returns 400. No actor identity is implied: individual accounts and protected audit access are separate future work.
