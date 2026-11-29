"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { Loading, useStaffData } from "@/components/Dash";
import StatusTag from "@/components/StatusTag";
import { ago, api, centsToDollars, dollarsToCents, money, type Part, type PurchaseOrder, type Supplier } from "@/lib/api";
import { PickError, usePickList } from "@/lib/pick-list";

function List() {
  const sp = useSearchParams();
  const { data, error } = useStaffData<{ purchase_orders: PurchaseOrder[] }>("/api/admin/purchase-orders");
  // a reorder hint on the Stock page links here with ?supplier=&part=&qty=&cost=
  const [creating, setCreating] = useState(sp.has("supplier"));

  return (
    <div className="stack">
      <div className="row between">
        <h1 style={{ margin: 0 }}>Purchase orders</h1>
        {!creating && <button className="btn small" onClick={() => setCreating(true)}>New purchase order</button>}
      </div>
      <p className="mute">Draft → ordered → received. Lines can arrive in parts; each receipt adds to stock on hand.</p>
      {creating && <CreateForm onCancel={() => setCreating(false)} />}
      {!data ? <Loading error={error} /> : data.purchase_orders.length === 0 ? <p className="mute">No purchase orders yet.</p> : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr><th>#</th><th>Supplier</th><th>Lines</th><th className="num">Total</th><th>Status</th><th>Created</th></tr>
            </thead>
            <tbody>
              {data.purchase_orders.map((po) => {
                const want = po.lines.reduce((n, l) => n + l.qty, 0);
                const got = po.lines.reduce((n, l) => n + l.qty_received, 0);
                return (
                  <tr key={po.id}>
                    <td><Link href={`/dashboard/new/purchase-orders/${po.id}`}>PO #{po.id}</Link></td>
                    <td>{po.supplier}{po.note && <div className="mute small">{po.note}</div>}</td>
                    <td className="small">
                      {po.lines.map((l) => l.part).join(", ")}
                      {po.status === "ordered" && got > 0 && <div><span className="tag warn">{got} of {want} received</span></div>}
                    </td>
                    <td className="num">{money(po.total_cents)}</td>
                    <td><StatusTag status={po.status} /></td>
                    <td className="mute small">{ago(po.created_at)}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

type Line = { part_id: string; qty: string; cost: string };

function CreateForm({ onCancel }: { onCancel: () => void }) {
  const sp = useSearchParams();
  const router = useRouter();
  const { items: suppliers, error: suppliersError } = usePickList<Supplier>("/api/admin/suppliers", "suppliers");
  const { items: parts, error: partsError } = usePickList<Part>("/api/admin/parts", "parts");
  const [supplierID, setSupplierID] = useState(sp.get("supplier") ?? "");
  const [note, setNote] = useState("");
  const [lines, setLines] = useState<Line[]>(() => {
    const cost = Number(sp.get("cost"));
    return sp.get("part")
      ? [{ part_id: sp.get("part")!, qty: sp.get("qty") ?? "1", cost: cost ? centsToDollars(cost) : "" }]
      : [{ part_id: "", qty: "1", cost: "" }];
  });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const supplier = suppliers.find((s) => String(s.id) === supplierID);
  const setLine = (i: number, patch: Partial<Line>) => {
    const next = lines.map((l, j) => (j === i ? { ...l, ...patch } : l));
    // picking a part fills in this supplier's price for it, if there is one
    if (patch.part_id && !next[i].cost) {
      const p = supplier?.prices.find((x) => String(x.part_id) === patch.part_id);
      if (p) next[i].cost = centsToDollars(p.price_cents);
    }
    setLines(next);
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const body = lines.map((l) => ({ part_id: Number(l.part_id), qty: Number(l.qty), unit_cost_cents: dollarsToCents(l.cost) }));
    if (body.some((l) => !l.part_id || !(l.qty > 0) || Number.isNaN(l.unit_cost_cents)))
      return setError("Each line needs a part, a quantity and a unit cost in dollars.");
    setError("");
    setBusy(true);
    try {
      const po = await api.post<PurchaseOrder>("/api/admin/purchase-orders", { supplier_id: Number(supplierID), note, lines: body });
      router.push(`/dashboard/new/purchase-orders/${po.id}`);
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  };

  return (
    <form className="card flat stack" onSubmit={submit}>
      <h3>New purchase order (draft)</h3>
      {error && <div className="error">{error}</div>}
      <div className="form-grid">
        <label className="field"><span>Supplier</span>
          <select value={supplierID} onChange={(e) => setSupplierID(e.target.value)} required>
            <option value="">Pick…</option>
            {suppliers.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </select>
          <PickError error={suppliersError} />
        </label>
        <label className="field"><span>Note (optional)</span><input value={note} onChange={(e) => setNote(e.target.value)} /></label>
      </div>
      <PickError error={partsError} />
      {lines.map((l, i) => (
        <div key={i} className="inline-form">
          <select value={l.part_id} onChange={(e) => setLine(i, { part_id: e.target.value })}>
            <option value="">Part…</option>
            {parts.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
          <input type="number" min={1} step={1} value={l.qty} onChange={(e) => setLine(i, { qty: e.target.value })} style={{ width: 80 }} aria-label="Quantity" />
          <input placeholder="Unit cost ($)" inputMode="decimal" value={l.cost} onChange={(e) => setLine(i, { cost: e.target.value })} style={{ width: 120 }} />
          {lines.length > 1 && <button type="button" className="btn small ghost" onClick={() => setLines(lines.filter((_, j) => j !== i))}>Remove</button>}
        </div>
      ))}
      <div className="row">
        <button type="button" className="btn small ghost" onClick={() => setLines([...lines, { part_id: "", qty: "1", cost: "" }])}>Add a line</button>
        <span className="spacer" />
        <button className="btn" disabled={busy}>Create draft</button>
        <button type="button" className="btn ghost" onClick={onCancel}>Cancel</button>
      </div>
    </form>
  );
}

export default function PurchaseOrders() {
  return <Suspense fallback={<Loading />}><List /></Suspense>;
}
