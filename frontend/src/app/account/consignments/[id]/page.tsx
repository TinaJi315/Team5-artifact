"use client";

import Link from "next/link";
import { useParams, useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useState } from "react";
import { Loading, PageLoading } from "@/components/Loading";
import StatusTag from "@/components/StatusTag";
import TestSheetView from "@/components/TestSheetView";
import { CONSIGNMENT_STEPS, EventLog, Steps } from "@/components/Timeline";
import { api, dollarsToCents, money, SLOT_LABELS, type Consignment } from "@/lib/api";
import { useMe } from "@/lib/me";

function Detail() {
  const { id } = useParams<{ id: string }>();
  const sp = useSearchParams();
  const { user, loading } = useMe();
  const [c, setC] = useState<Consignment | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [countering, setCountering] = useState(false);
  const [counter, setCounter] = useState("");

  const load = useCallback(async () => {
    try {
      setC(await api.get<Consignment>(`/api/consignments/${id}`));
    } catch (e) {
      setError((e as Error).message);
    }
  }, [id]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- fetch once the session is known
    if (user) load();
  }, [user, load]);

  const respond = async (action: string, counter_cents?: number) => {
    setError("");
    setBusy(true);
    try {
      await api.post(`/api/consignments/${id}/respond`, { action, counter_cents });
      setCountering(false);
      await load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const sendCounter = (e: React.FormEvent) => {
    e.preventDefault();
    const cents = dollarsToCents(counter);
    if (Number.isNaN(cents)) return setError("Enter your price in dollars.");
    respond("counter", cents);
  };

  const addPhoto = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    try {
      await api.upload(`/api/consignments/${id}/photos`, file);
      await load();
    } catch (err) {
      setError((err as Error).message);
    }
    e.target.value = "";
  };

  if (loading) return <PageLoading />;
  if (!user) return <div className="page narrow"><p><Link href={`/login?next=/account/consignments/${id}`}>Log in</Link> to see this.</p></div>;
  if (!c) return <div className="page narrow"><Loading error={error} /></div>;

  const specs = c.cpu_name && c.gpu_name;
  return (
    <div className="page narrow">
      <p className="small"><Link href="/account">← Account</Link></p>
      <div className="row between">
        <h1>{specs ? `${c.cpu_name} · ${c.gpu_name}` : `Consignment #${c.id}`}</h1>
        <StatusTag status={c.status} />
      </div>
      {error && <div className="error">{error}</div>}
      {sp.get("photos") === "failed" && <div className="error">Your application was sent, but some photos did not upload.</div>}

      <div className="stack">
        <Steps steps={CONSIGNMENT_STEPS} status={c.status} />

        {c.status === "rejected" && c.review_note && <div className="notice">{c.review_note}</div>}

        {c.status === "accepted_for_intake" && (
          <div className="notice">
            <strong>Next: get the PC to us.</strong>
            <div style={{ whiteSpace: "pre-wrap" }}>{c.intake_instructions || "Instructions will appear here."}</div>
          </div>
        )}

        {c.status === "price_proposed" && (
          <div className="card">
            <h2>Proposed price</h2>
            <PriceBreakdown c={c} price={c.proposed_cents} />
            {countering ? (
              <form onSubmit={sendCounter} className="row" style={{ marginTop: 12 }}>
                <input style={{ maxWidth: 160 }} inputMode="decimal" placeholder="Your price ($)" value={counter} onChange={(e) => setCounter(e.target.value)} />
                <button className="btn" disabled={busy}>Send counter-offer</button>
                <button type="button" className="btn ghost" onClick={() => setCountering(false)}>Cancel</button>
              </form>
            ) : (
              <div className="row" style={{ marginTop: 12 }}>
                <button className="btn" disabled={busy} onClick={() => respond("accept")}>Accept</button>
                {!c.counter_used && <button className="btn secondary" disabled={busy} onClick={() => setCountering(true)}>Counter</button>}
                <button className="btn ghost" disabled={busy} onClick={() => confirm("Decline and have the PC sent back?") && respond("decline")}>Decline</button>
              </div>
            )}
            {c.counter_used && <p className="mute small" style={{ marginTop: 8 }}>You have already used your one counter-offer.</p>}
          </div>
        )}

        {c.status === "countered" && (
          <div className="notice">You countered with {money(c.counter_cents)}. We will review it and come back to you.</div>
        )}

        {(c.status === "listed" || c.status === "reserved" || c.status === "sold" || c.status === "payout_recorded") && (
          <div className="card">
            <h2>{c.status === "payout_recorded" ? "Payout" : "Price"}</h2>
            <PriceBreakdown c={c} price={c.final_cents ?? c.price_cents} />
            {c.status === "listed" && (
              <button className="btn ghost small" style={{ marginTop: 12 }} disabled={busy}
                onClick={() => confirm("Withdraw this PC from sale? It will be sent back to you.") && respond("withdraw")}>
                Withdraw from sale
              </button>
            )}
          </div>
        )}

        <div className="card flat">
          <h3>Your application</h3>
          <p style={{ whiteSpace: "pre-wrap" }}>{c.description}</p>
          <p className="mute small">{c.city} · {c.handoff === "ship" ? "You ship it" : "You drop it off"}</p>
          {c.files?.filter((f) => f.slot === "seller_photo").length ? (
            <div className="grid" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(120px, 1fr))" }}>
              {c.files.filter((f) => f.slot === "seller_photo").map((f) => (
                // eslint-disable-next-line @next/next/no-img-element -- uploaded files served by the API
                <img key={f.id} className="thumb" src={f.path} alt={SLOT_LABELS[f.slot]} />
              ))}
            </div>
          ) : null}
          {c.status === "applied" && (
            <label className="field" style={{ marginTop: 12 }}><span>Add a photo</span>
              <input type="file" accept="image/*" onChange={addPhoto} />
            </label>
          )}
        </div>

        {c.grade && (
          <div className="card flat">
            <h3>Test results · Grade {c.grade}</h3>
            {c.condition_notes && <p>{c.condition_notes}</p>}
            <TestSheetView tests={c.tests} />
          </div>
        )}

        <div className="card flat">
          <h3>History</h3>
          <EventLog events={c.events} />
        </div>
      </div>
    </div>
  );
}

// Fee and payout come from the API as stored; nothing is recomputed here.
function PriceBreakdown({ c, price }: { c: Consignment; price: number | null }) {
  return (
    <table>
      <tbody>
        <tr><td>Sale price</td><td className="num"><strong>{money(price)}</strong></td></tr>
        <tr><td>Our fee ({c.fee_percent}%)</td><td className="num">{c.fee_cents != null ? `− ${money(c.fee_cents)}` : "—"}</td></tr>
        <tr><td>You receive</td><td className="num"><strong>{money(c.payout_cents)}</strong></td></tr>
      </tbody>
    </table>
  );
}

export default function ConsignmentPage() {
  return <Suspense fallback={<PageLoading />}><Detail /></Suspense>;
}
