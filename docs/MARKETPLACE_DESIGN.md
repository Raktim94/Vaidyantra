# Marketplace design: several providers (proposal, not built)

Status: proposal for epic #210. Nothing here is implemented. It needs the owner's approval before any schema change, as `AGENTS.md` requires.

## What exists today
One installation is one facility (`staff_facility.singleton`). Patient accounts, dependents and appointment requests (`customer_*`, `online_booking_requests`) belong to that facility. Reception answers requests by hand.

## Recommended approach: federation, not one shared database
Keep each provider as its own independent installation. Add a separate, thin **directory service** that lists providers and routes requests. This matches the epic: a provider keeps operating when the marketplace is disconnected, and the platform never holds clinical records.

1. **Provider publishes a signed profile.** The installation already serves `/api/public/facility`. The directory stores only that profile and the provider's base URL.
2. **Onboarding and approval.** A provider applies with its URL and a registration document. A platform admin verifies it and marks it approved or suspended. Unapproved providers are never listed.
3. **Provider connection.** The directory issues a scoped, revocable API key. The installation uses it to receive requests and to report decisions. Revoking the key disconnects the provider without affecting its own work.
4. **Request routing.** A patient account lives in the directory. A request is sent to the chosen provider with the minimum data (name, date of birth, reason, contact). The provider answers through the existing Online requests tab.
5. **Reliability.** Requests carry an idempotency key. Delivery retries with back-off and signed webhooks. A timeout shows "pending", never "confirmed".

## Why not a multi-tenant schema in this database
It would put every provider's patients, staff and records in one database, and a single isolation bug would leak across providers. It would also rewrite most of the existing code, which assumes one facility.

## Decisions needed from the owner
- Launch country and the legal rules for listing providers.
- Who runs the directory, and whether commission or payments are in scope.
- Which providers join the pilot, and how many.

## First slice once approved
A directory service with provider application, admin approval, a public provider list, and one signed request delivered to one real installation, with tests for revocation, replay and disconnection.
