# Synthetic outpatient queue policy

9 December 2026. Implements the operational portion of REQ-007 and issue #8.
The participant authorized continued outpatient walk-in policy work. This is
not evidence of a real hospital's approved policy or clinical validation.

An installation has no implicit queue policy. Its scheduling administrator
publishes whether reception may use an expedited operational band. Both bands
use original-admission FIFO; payment is absent from the contract. Reception
records a reason and its authenticated identity on every admission or priority
change. An active queue blocks policy replacement. The facility lock serializes
admission and policy publication using the same lock order as booking.

Walk-ins use an ordinary capacity-backed appointment first. Admission and
check-in commit together and never expand capacity. The two-step registration /
booking / admission workflow leaves a booked visit visible if admission fails;
exact retries cannot duplicate the admission or change its ticket. Late visits
remain explicitly late; terminal visits cannot re-enter. A clinical urgent-care
assessment must happen through qualified local care workflows, outside this
operational queue.

Public display data contains random tickets, service and reception status only.
Private appointment identity, timing, reasons, policy history and staff identity
remain behind staff authorization. No patient message is sent. Staff operations
and the display feed are APIs; a protected staff UI and kiosk presentation are
not claimed by this slice. Cancellation after care starts and linked downstream
work remain open in #8 and the shared-task work in #5.
