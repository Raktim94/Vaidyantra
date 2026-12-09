# Follow-up concurrency

Status: investigation, 9 December 2026. A staff follow-up list is a snapshot.
The current clear-delay action posts a zero estimate without identifying the
estimate displayed. Another staff member can record a newer delay after the list
loads; clearing the stale row can then hide that newer delay. Contact follow-up
has the analogous risk: recording contact based on an older attempt can supersede
a later failed attempt. These races are not covered by the current browser test.

The server should accept an expected latest record ID for snapshot-based actions,
compare it under the appointment row lock, and reject stale changes with 409.
The expected ID must be persisted with the idempotency receipt so an exact retry
continues to return the original result even after a later update. Old API clients
need an explicit compatibility decision; silently claiming concurrency safety
for legacy unguarded writes would be incorrect. Staff UI should carry the IDs
from the displayed snapshots and surface a refresh path after a stale conflict.
Add integration cases for two staff actions, replay after a subsequent update and
key reuse with a different expected ID, then run one isolated LOQ batch.
