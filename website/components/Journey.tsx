'use client';
import { useState } from 'react';

const steps = [
  { t: 'Find or register', s: 'Look up a synthetic patient or create a sample record.', h: 'Start with the patient', d: 'Search by name or code, or register someone new. Near matches are flagged so duplicates are easier to avoid.', get: 'A patient record ready for the next step.' },
  { t: 'Book a time', s: 'Select a service and an available slot.', h: 'Choose a service and a slot', d: 'Pick a service and an open time. Capacity and patient conflicts are checked before the booking is saved.', get: 'A confirmed appointment with no double booking.' },
  { t: 'Welcome the arrival', s: 'Check the patient in and follow the queue.', h: 'Check in at the desk', d: 'Mark the patient as arrived and watch the outpatient queue update as the day moves along.', get: 'A live queue the whole front desk can read.' },
  { t: 'Record the handoff', s: 'Mark the administrative handoff and review history.', h: 'Hand over, then look back', d: 'Record the administrative handoff and review the visit history. This is an operational step, not a clinical record.', get: 'A visit history with every handoff on it.' },
];

export default function Journey() {
  const [i, setI] = useState(0);
  const cur = steps[i];
  return (
    <div className="journey">
      <div className="journey-list" role="tablist" aria-label="Reception journey steps">
        {steps.map((s, n) => (
          <button key={s.t} role="tab" id={`jt-${n}`} aria-selected={n === i} aria-controls="jp" tabIndex={n === i ? 0 : -1}
            className={n === i ? 'jstep on' : 'jstep'} onClick={() => setI(n)}
            onKeyDown={(e) => { if (e.key === 'ArrowDown' || e.key === 'ArrowRight') { e.preventDefault(); setI((n + 1) % steps.length); document.getElementById(`jt-${(n + 1) % steps.length}`)?.focus(); } if (e.key === 'ArrowUp' || e.key === 'ArrowLeft') { e.preventDefault(); const p = (n + steps.length - 1) % steps.length; setI(p); document.getElementById(`jt-${p}`)?.focus(); } }}>
            <b>{String(n + 1).padStart(2, '0')}</b>
            <span><strong>{s.t}</strong><small>{s.s}</small></span>
          </button>
        ))}
      </div>
      <div className="journey-panel" id="jp" role="tabpanel" aria-labelledby={`jt-${i}`}>
        <p className="mono-label">Step {String(i + 1).padStart(2, '0')} · {cur.t}</p>
        <h3>{cur.h}</h3>
        <p>{cur.d}</p>
        <h4>What you get</h4>
        <div className="callout">{cur.get}</div>
      </div>
    </div>
  );
}
