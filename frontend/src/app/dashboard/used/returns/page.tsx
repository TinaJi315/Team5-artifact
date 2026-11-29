"use client";

import Link from "next/link";
import { useState } from "react";
import { countBy, Loading, Tabs, useStaffData, type Run } from "@/components/Dash";
import StatusTag from "@/components/StatusTag";
import { ago, api, money, type UsedOrder } from "@/lib/api";

const TABS: [string, string][] = [
  ["pending", "To decide"],
  ["approved", "Approved"],
  ["denied", "Denied"],
];

export default function Returns() {
  const { data, error, busy, run } = useStaffData<{ orders: UsedOrder[] }>("/api/admin/used-orders");
  const [tab, setTab] = useState("pending");
  const withReturn = data?.orders.filter((o) => o.return) ?? [];
  const counts = countBy(withReturn, (o) => o.return!.decision);
  const rows = withReturn.filter((o) => o.return!.decision === tab);

  return (
    <div className="stack">
      <h1>Returns</h1>
      <p className="mute">
        Returns are only for &ldquo;not as described&rdquo; within the guarantee. Approve, then mark the order returned when the PC
        is back: its consignment goes back to testing. Denying puts the order back to delivered.
      </p>
      <Tabs tabs={TABS} value={tab} onChange={setTab} counts={counts} />
      {data && error && <div className="error">{error}</div>}
      {!data ? <Loading error={error} /> : rows.length === 0 ? <p className="mute">Nothing here.</p> : rows.map((o) => (
        <ReturnCard key={o.id} o={o} busy={busy} run={run} />
      ))}
    </div>
  );
}

function ReturnCard({ o, busy, run }: { o: UsedOrder; busy: boolean; run: Run }) {
  const [note, setNote] = useState("");
  const r = o.return!;
  const decide = (decision: "approved" | "denied") => {
    if (decision === "denied" && !note.trim()) return alert("Say why the return is denied.");
    if (decision === "denied" && !confirm("Deny this return? The order goes back to delivered.")) return;
    run(() => api.post(`/api/admin/used-orders/${o.id}/return-decision`, { decision, note }));
  };
  return (
    <div className="card flat stack">
      <div className="row between">
        <span>
          <b>Order #{o.id} {o.title}</b>{" "}
          <span className="mute small">
            {o.customer} · opened {ago(r.created_at)} · <Link href={`/dashboard/used/consignments/${o.consignment_id}`}>consignment #{o.consignment_id}</Link>
          </span>
        </span>
        <span className="row"><span>{money(o.price_cents)}</span><StatusTag status={o.status} /></span>
      </div>
      <p style={{ whiteSpace: "pre-wrap", margin: 0 }}>{r.reason}</p>
      {r.photos.length > 0 && (
        <div className="thumbs">
          {r.photos.map((p) => (
            <a key={p} href={p} target="_blank" rel="noreferrer">
              {/* eslint-disable-next-line @next/next/no-img-element -- uploaded files served by the API */}
              <img className="thumb" src={p} alt="Return photo" />
            </a>
          ))}
        </div>
      )}
      {r.decision !== "pending" && (
        <div className="small">
          {r.decision === "approved" ? "Approved" : "Denied"}{r.decided_at ? ` ${ago(r.decided_at)}` : ""}{r.decision_note ? `: ${r.decision_note}` : ""}
        </div>
      )}
      {r.decision === "pending" && o.status === "return_requested" && (
        <div className="inline-form">
          <input placeholder="Note (required to deny)" value={note} onChange={(e) => setNote(e.target.value)} maxLength={2000} style={{ flex: 1 }} />
          <button className="btn small" disabled={busy} onClick={() => decide("approved")}>Approve return</button>
          <button className="btn small ghost" disabled={busy} onClick={() => decide("denied")}>Deny</button>
        </div>
      )}
      {o.status === "return_approved" && (
        <div>
          <button className="btn small" disabled={busy}
            onClick={() => run(() => api.post(`/api/admin/used-orders/${o.id}/status`, { status: "returned", note: "PC back with us" }))}>
            Mark returned (PC back with us)
          </button>
        </div>
      )}
    </div>
  );
}
