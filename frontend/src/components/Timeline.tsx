import type { Event } from "@/lib/api";
import { ago } from "@/lib/api";
import { statusLabel } from "./StatusTag";

// Happy-path steps per kind of order; off-path states (cancelled, returns) show as a single tag instead.
export const SHOP_STEPS = ["placed", "building", "shipped", "delivered"];
export const USED_STEPS = ["placed", "shipped", "delivered"];
export const CONSIGNMENT_STEPS = [
  "applied", "accepted_for_intake", "received", "testing", "tested", "price_proposed", "listed", "sold", "payout_recorded",
];

export function Steps({ steps, status }: { steps: string[]; status: string }) {
  const at = steps.indexOf(status);
  if (at < 0) return <span className="tag warn">{statusLabel(status)}</span>;
  return (
    <div className="row" style={{ gap: 6 }}>
      {steps.map((s, i) => (
        <span key={s} className={`tag ${i <= at ? "ok" : ""}`}>{statusLabel(s)}</span>
      ))}
    </div>
  );
}

// Status history from the API's `events`, newest last.
export function EventLog({ events }: { events?: Event[] }) {
  if (!events?.length) return null;
  return (
    <ul className="timeline">
      {events.map((e, i) => (
        <li key={i}>
          <strong>{statusLabel(e.status)}</strong> <span className="mute small">{ago(e.created_at)}</span>
          {e.note ? <div className="small">{e.note}</div> : null}
        </li>
      ))}
    </ul>
  );
}

export default function Timeline({ steps, status, events }: { steps: string[]; status: string; events?: Event[] }) {
  return (
    <div className="stack">
      <Steps steps={steps} status={status} />
      <EventLog events={events} />
    </div>
  );
}
