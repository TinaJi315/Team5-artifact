"use client";

import { useState } from "react";
import { Loading, useStaffData, type Run } from "@/components/Dash";
import { api, centsToDollars, dollarsToCents, money, type Part, type Supplier } from "@/lib/api";
import { PickError, usePickList } from "@/lib/pick-list";

export default function Suppliers() {
  const { data, error, busy, run } = useStaffData<{ suppliers: Supplier[] }>("/api/admin/suppliers");
  const { items: parts, error: partsError } = usePickList<Part>("/api/admin/parts", "parts");
  const [adding, setAdding] = useState(false);

  return (
    <div className="stack">
      <div className="row between">
        <h1 style={{ margin: 0 }}>Suppliers</h1>
        <button className="btn small" onClick={() => setAdding(true)}>Add a supplier</button>
      </div>
      <p className="mute">Where new-PC parts come from, with each supplier&rsquo;s price and lead time per part. The cheapest price drives the reorder hint.</p>
      {data && error && <div className="error">{error}</div>}
      {adding && (
        <SupplierForm busy={busy} onCancel={() => setAdding(false)}
          onSave={async (b) => { if (await run(() => api.post("/api/admin/suppliers", b))) setAdding(false); }} />
      )}
      {!data ? <Loading error={error} /> : data.suppliers.length === 0 ? <p className="mute">No suppliers yet.</p> :
        data.suppliers.map((s) => <SupplierCard key={s.id} s={s} parts={parts} partsError={partsError} busy={busy} run={run} />)}
    </div>
  );
}

type SupplierBody = { id?: number; name: string; contact: string; notes: string };

function SupplierForm({ s, busy, onSave, onCancel }: {
  s?: Supplier; busy: boolean; onSave: (b: SupplierBody) => void; onCancel: () => void;
}) {
  const [f, setF] = useState({ name: s?.name ?? "", contact: s?.contact ?? "", notes: s?.notes ?? "" });
  return (
    <form className="card flat" onSubmit={(e) => { e.preventDefault(); onSave({ ...(s ? { id: s.id } : {}), ...f }); }}>
      <div className="form-grid">
        <label className="field"><span>Name</span><input value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} required /></label>
        <label className="field"><span>Contact</span><input value={f.contact} onChange={(e) => setF({ ...f, contact: e.target.value })} /></label>
      </div>
      <label className="field"><span>Notes</span>
        <textarea value={f.notes} onChange={(e) => setF({ ...f, notes: e.target.value })} style={{ minHeight: 60 }} />
      </label>
      <div className="row">
        <button className="btn" disabled={busy}>{s ? "Save supplier" : "Add supplier"}</button>
        <button type="button" className="btn ghost" onClick={onCancel}>Cancel</button>
      </div>
    </form>
  );
}

function SupplierCard({ s, parts, partsError, busy, run }: { s: Supplier; parts: Part[]; partsError: string; busy: boolean; run: Run }) {
  const [editing, setEditing] = useState(false);
  const [price, setPrice] = useState({ part_id: "", dollars: "", lead_days: "" });
  const [err, setErr] = useState("");

  const setPartPrice = async (e: React.FormEvent) => {
    e.preventDefault();
    const cents = dollarsToCents(price.dollars);
    if (!price.part_id) return setErr("Pick a part.");
    if (Number.isNaN(cents)) return setErr("Enter the price in dollars.");
    setErr("");
    const ok = await run(() => api.post(`/api/admin/suppliers/${s.id}/prices`, {
      part_id: Number(price.part_id), price_cents: cents, lead_days: Number(price.lead_days) || 0,
    }));
    if (ok) setPrice({ part_id: "", dollars: "", lead_days: "" });
  };

  if (editing)
    return <SupplierForm s={s} busy={busy} onCancel={() => setEditing(false)}
      onSave={async (b) => { if (await run(() => api.post("/api/admin/suppliers", b))) setEditing(false); }} />;

  return (
    <div className="card flat stack">
      <div className="row between">
        <span><b>{s.name}</b> <span className="mute small">{s.contact}</span></span>
        <button className="btn small ghost" onClick={() => setEditing(true)}>Edit</button>
      </div>
      {s.notes && <p className="small" style={{ margin: 0, whiteSpace: "pre-wrap" }}>{s.notes}</p>}
      {s.prices.length > 0 ? (
        <div className="table-wrap">
          <table>
            <thead><tr><th>Part</th><th className="num">Price</th><th className="num">Lead time</th><th></th></tr></thead>
            <tbody>
              {s.prices.map((p) => (
                <tr key={p.part_id}>
                  <td>{p.part}</td>
                  <td className="num">{money(p.price_cents)}</td>
                  <td className="num">{p.lead_days} days</td>
                  <td className="num">
                    <button className="btn small ghost" onClick={() => setPrice({ part_id: String(p.part_id), dollars: centsToDollars(p.price_cents), lead_days: String(p.lead_days) })}>
                      Change
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : <p className="mute small">No part prices yet.</p>}
      {err && <div className="error">{err}</div>}
      <form className="inline-form" onSubmit={setPartPrice}>
        <select value={price.part_id} onChange={(e) => setPrice({ ...price, part_id: e.target.value })}>
          <option value="">Part…</option>
          {parts.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
        </select>
        <input placeholder="Price ($)" inputMode="decimal" value={price.dollars} onChange={(e) => setPrice({ ...price, dollars: e.target.value })} style={{ width: 110 }} />
        <input placeholder="Lead days" type="number" min={0} value={price.lead_days} onChange={(e) => setPrice({ ...price, lead_days: e.target.value })} style={{ width: 100 }} />
        <button className="btn small" disabled={busy}>Set price</button>
      </form>
      <PickError error={partsError} />
    </div>
  );
}
