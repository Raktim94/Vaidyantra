# Reception message drafts

Status: proposed, 9 December 2026. Issue #8 requires preparation and delay
messages. The synthetic system currently records contact attempts but does not
prepare or send their content. Sending remains separately authorized.

A staff-authenticated draft should reference the appointment and database
instance and capture its purpose (preparation or delay), a versioned template,
the precise generated content, requester and time. Delay content must describe
an uncertain estimate as uncertain, use the latest recorded delay at draft time,
and retain its source record so later edits cannot misrepresent what was prepared.
A preparation template must be explicitly published by authorized staff rather
than inventing medical instructions. A draft is not evidence of contact, sending,
delivery or acknowledgment. Reception can copy or use an assisted route outside
the system and record its outcome through the existing notice-attempt workflow.

Requests must recheck write authorization and database identity within the
transaction. A request key binds the actor, appointment, purpose, template and
source snapshot; a retry returns the original draft even if the delay later
changes. Unavailable or stale inputs must fail visibly. Draft history is staff
only. No patient identity or message content belongs in the public queue feed.

Before implementation, define the authorized template publication role, immutable
versions and a safe bounded substitution vocabulary. Test template validation,
stale delay selection, authorization and replay against a fresh isolated database.
No external delivery provider or real patient data is authorized by this design.
