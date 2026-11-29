"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useState } from "react";
import { Loading, PageLoading } from "@/components/Loading";
import ShipAddress from "@/components/ShipAddress";
import StatusTag from "@/components/StatusTag";
import Timeline, { USED_STEPS } from "@/components/Timeline";
import { api, money, type UsedOrder } from "@/lib/api";
import { useMe } from "@/lib/me";

const DECISION: Record<string, string> = { pending: "Waiting for our decision", approved: "Approved", denied: "Not approved" };

function Inner() {
  const { id } = useParams<{ id: string }>();
  const { user, loading } = useMe();
  const [o, setO] = useState<UsedOrder | null>(null);
  const [error, setError] = useState("");
  const [reason, setReason] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  const [now] = useState(() => Date.now());

  const load = useCallback(async () => {
    try {
      setO(await api.get<UsedOrder>(`/api/used-orders/${id}`));
    } catch (e) {
      setError((e as Error).message);
    }
  }, [id]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- fetch once the session is known
    if (user) load();
  }, [user, load]);

  const sendReturn = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      await api.post(`/api/used-orders/${id}/return`, { reason });
      for (const file of files) await api.upload(`/api/used-orders/${id}/return/photos`, file);
      setReason("");
      setFiles([]);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      await load();
      setBusy(false);
    }
  };

  if (loading) return <PageLoading />;
  if (!user) return <div className="page narrow"><p><Link href={`/login?next=/account/used-orders/${id}`}>Log in</Link> to see this.</p></div>;
  if (!o) return <div className="page narrow"><Loading error={error} /></div>;

  const deadline = o.return_deadline ? new Date(o.return_deadline) : null;
  const eligible = o.status === "delivered" && !o.return && deadline != null && deadline.getTime() > now;
  const fmt = (d: Date) => d.toLocaleDateString("en-CA", { year: "numeric", month: "long", day: "numeric" });

  return (
    <div className="page narrow">
      <p className="small"><Link href="/account">← Account</Link></p>
      <div className="row between"><h1>{o.title}</h1><StatusTag status={o.status} /></div>
      <p className="mute">Order #{o.id} · {money(o.price_cents)}</p>
      {error && <div className="error">{error}</div>}

      <div className="stack">
        <Timeline steps={USED_STEPS} status={o.status} events={o.events} />

        {o.tracking_number && <div className="notice">{o.carrier || "Carrier"}: {o.tracking_number}</div>}

        <div className="card flat">
          <h3>Ship to</h3>
          <ShipAddress ship={o.ship} />
        </div>

        {deadline && (
          <div className="notice">
            Return deadline: <strong>{fmt(deadline)}</strong>. Returns are only accepted if the PC is not as described.
          </div>
        )}

        {eligible && (
          <form onSubmit={sendReturn} className="card">
            <h2>Request a return</h2>
            <label className="field"><span>How does the PC differ from the listing?</span>
              <textarea required minLength={10} value={reason} onChange={(e) => setReason(e.target.value)} />
            </label>
            <label className="field"><span>Photos (optional)</span>
              <input type="file" accept="image/*" multiple onChange={(e) => setFiles(Array.from(e.target.files ?? []))} />
            </label>
            <button className="btn" disabled={busy}>{busy ? "Sending…" : "Send return request"}</button>
          </form>
        )}

        {o.status === "delivered" && !o.return && !eligible && deadline && (
          <p className="mute">The return window has ended. Faults after it go through support.</p>
        )}

        {o.return && (
          <div className="card flat">
            <h3>Return request · {DECISION[o.return.decision] ?? o.return.decision}</h3>
            <p style={{ whiteSpace: "pre-wrap" }}>{o.return.reason}</p>
            {o.return.photos.length > 0 && (
              <div className="grid" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(120px, 1fr))" }}>
                {o.return.photos.map((p) => (
                  // eslint-disable-next-line @next/next/no-img-element -- uploaded files served by the API
                  <img key={p} className="thumb" src={p} alt="Return photo" />
                ))}
              </div>
            )}
            {o.return.decision_note && <p className="notice">{o.return.decision_note}</p>}
          </div>
        )}
      </div>
    </div>
  );
}

export default function UsedOrderPage() {
  return <Suspense fallback={<PageLoading />}><Inner /></Suspense>;
}
