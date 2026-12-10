# Vaidyantra tutorial: outpatient reception demo

This walkthrough uses synthetic data in the loopback demo. Vaidyantra is a prototype, not clinical software; do not enter real patient information. A reception handoff records administrative progress, not a completed consultation.

## Start the demo

Follow the prerequisites and startup commands in [Run the hospital reception demo](README.md#run-the-hospital-reception-demo). Open `http://localhost:8080` on the same machine. The default demo has one synthetic facility in India Standard Time and no browser sign-in.

![Desktop reception workspace with patient lookup, booking and a synthetic appointment queue](docs/assets/reception-desktop.png)

## Register and find a patient

1. Under **New patient?**, enter a four-digit synthetic code such as `0042`, then select **Register patient**.
2. Enter the code under **Find by patient code** and select **Find patients**. Leave the search blank to display the latest synthetic patients.
3. In the booking form, select the matching demo patient.

## Book an appointment

1. Choose a **Booking and queue date**, a service and an available time. Availability accounts for the patient's other bookings and configured capacity.
2. Select **Book appointment** and check the appointment queue for the scheduled visit.
3. A scheduled visit can be cancelled from its queue row, releasing capacity. The API also supports optional expiring holds, while this browser books immediately.

![A scheduled synthetic appointment ready for check-in](docs/assets/tutorial/scheduled-appointment.png)

## Check in, hand off and inspect history

1. Select **Check in** on a scheduled queue row when the synthetic patient arrives.
2. Select **Hand off** after check-in to record the reception handoff.
3. Expand **History** on the row to inspect the persisted status events. Use the status filter to narrow the selected day's queue.

![A checked-in synthetic appointment ready for handoff](docs/assets/tutorial/checked-in-appointment.png)

## Recover an interrupted booking

If the browser cannot confirm a booking, it retains the request locally and shows **Check the booking result**. Keep the same browser and site data, then select **Retry original booking**. The same request key is reused to recover the original result rather than creating a second booking. If the demo database has been replaced, an old request cannot be applied to the new instance; follow the visible recovery instructions.

<img src="docs/assets/reception-recovery-mobile.png" alt="Mobile booking recovery with a Retry original booking button" width="300">

## Responsive and dark views

The same reception workspace adapts to mobile and tablet widths. A dark color scheme is available according to the interface theme.

![Tablet reception view](docs/assets/reception-tablet.png)

![Dark theme reception view](docs/assets/reception-dark.png)

![Reception history after a synthetic check-in and handoff](docs/assets/tutorial/reception-can-register-book-check-in-and-hand-off-a-patient.png)

## Staff workspace and follow-up

The staff workspace at `/staff/` requires a valid staff session and role in staff mode. The repository does not yet provide browser sign-in or a real identity provider; the browser tests use synthetic session fixtures. These are integration-demo workflows, not a deployment guide for real staff accounts. See the [staff session decision](docs/decisions/STAFF_SESSION_FOUNDATION.md) and [reception API](docs/RECEPTION_API.md).

The screenshots in this section come from LOQ browser tests with **mocked synthetic staff sessions and API responses**. They illustrate the interface and do not demonstrate live authentication or delivery.

![Synthetic staff queue admission view](docs/assets/tutorial/staff-queue-admission-retries-with-the-same-policy-and-instance.png)

With a suitable synthetic session:

1. Select a facility date and **Load follow-up** to review delays and contact attempts. A provider ID can narrow affected visits.
2. Record an unknown delay, update an estimate, or clear a delay as appropriate. Refresh a stale list before trying a changed item again.
3. For an affected visit, find a replacement time and confirm **Move appointment**. When a response is interrupted, **Retry follow-up** repeats the original request.
4. Select a message template and prepare a delay or preparation draft. The draft is not sent; contact attempts record actions taken outside the system.
5. Load the outpatient queue to admit an eligible visit and record its kind, priority and reason under the current published policy.

![Synthetic delay estimate ready to update](docs/assets/tutorial/delay-update.png)

![Synthetic rescheduling options](docs/assets/tutorial/reschedule-confirmation.png)

![Synthetic prepared delay message marked as not sent](docs/assets/tutorial/staff-can-prepare-a-delay-message-without-sending-it.png)

## Cancellation-review ownership

A cancellation review records downstream work without cancelling clinical orders or changing the appointment by itself. The requester remains accountable until an offered receiver accepts.

1. Open the relevant review and inspect its owner, revision and any pending offer.
2. The current owner can enter a receiver ID and reason, then **Offer to receiver**. The receiver can accept or decline; the owner can record an unavailable receiver.
3. Load review history to inspect recorded actions. The owner can record an escalation note without transferring ownership.
4. If a configured escalation contact has due work, that contact can acknowledge it. Acknowledgment records awareness and does not resolve the review or send a message.
5. The owner can resolve a review when there is no pending offer. Refresh after a revision conflict; use the offered retry control for an unconfirmed action.

![Synthetic cancellation review and its recorded history](docs/assets/tutorial/staff-can-inspect-handoff-history-without-losing-the-current-owner.png)

## Policy administration

A synthetic scheduling administrator can publish outpatient queue policy and cancellation-review response targets in the staff workspace, with a reason. A configured escalation contact can receive due work inside the system. Published policy versions and review deadlines are recorded; no external notification delivery is implemented.

![Synthetic policy administration screen](docs/assets/tutorial/scheduling-admin-publishes-a-policy-with-recoverable-session-bound-retry.png)

## Workflow screenshot gallery

These captures show the final visible states of the LOQ browser scenarios on 10 December 2026. Staff data and responses are mocked fixtures. The gallery includes intermediate and final states; it does not cover every possible error or API-only action.

- [Escalation contact retries acknowledgment without transferring review ownership](docs/assets/tutorial/escalation-contact-retries-acknowledgment-without-transferring-review-ownership.png)
- [Reception can register book check in and hand off a patient](docs/assets/tutorial/reception-can-register-book-check-in-and-hand-off-a-patient.png)
- [Scheduling admin publishes a policy with recoverable session bound retry](docs/assets/tutorial/scheduling-admin-publishes-a-policy-with-recoverable-session-bound-retry.png)
- [Staff can begin follow up for an affected visit without overwriting existing records](docs/assets/tutorial/staff-can-begin-follow-up-for-an-affected-visit-without-overwriting-existing-records.png)
- [Staff can inspect handoff history without losing the current owner](docs/assets/tutorial/staff-can-inspect-handoff-history-without-losing-the-current-owner.png)
- [Staff can offer a review and recover from a rejected receiver](docs/assets/tutorial/staff-can-offer-a-review-and-recover-from-a-rejected-receiver.png)
- [Staff can prepare a delay message without sending it](docs/assets/tutorial/staff-can-prepare-a-delay-message-without-sending-it.png)
- [Staff can prepare a preparation message with a safe retry](docs/assets/tutorial/staff-can-prepare-a-preparation-message-with-a-safe-retry.png)
- [Staff can record an escalation note without transferring ownership](docs/assets/tutorial/staff-can-record-an-escalation-note-without-transferring-ownership.png)
- [Staff can refresh and clear a rejected stale follow up](docs/assets/tutorial/staff-can-refresh-and-clear-a-rejected-stale-follow-up.png)
- [Staff can update an existing delay using its displayed version](docs/assets/tutorial/staff-can-update-an-existing-delay-using-its-displayed-version.png)
- [Staff follow up clears a delay with instance bound retry](docs/assets/tutorial/staff-follow-up-clears-a-delay-with-instance-bound-retry.png)
- [Staff queue admission retries with the same policy and instance](docs/assets/tutorial/staff-queue-admission-retries-with-the-same-policy-and-instance.png)
- [Staff rescheduling retries the original destination after a lost response](docs/assets/tutorial/staff-rescheduling-retries-the-original-destination-after-a-lost-response.png)
- [Staff review retries the same action after a lost response](docs/assets/tutorial/staff-review-retries-the-same-action-after-a-lost-response.png)

- [Affected visit](docs/assets/tutorial/affected-visit.png)
- [Checked in appointment](docs/assets/tutorial/checked-in-appointment.png)
- [Delay update](docs/assets/tutorial/delay-update.png)
- [Queue admission](docs/assets/tutorial/queue-admission.png)
- [Reschedule confirmation](docs/assets/tutorial/reschedule-confirmation.png)
- [Review offer](docs/assets/tutorial/review-offer.png)
- [Scheduled appointment](docs/assets/tutorial/scheduled-appointment.png)

## What is not yet available

The demo does not provide a real identity provider, patient portal, clinical order cancellation, a notification sender or provider, or a production deployment. See the [roadmap](ROADMAP.md) for the broader hospital-management scope and [verification notes](VERIFICATION.md) for test limits.
