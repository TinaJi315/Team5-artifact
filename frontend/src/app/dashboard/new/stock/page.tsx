"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Loading, useStaffData } from "@/components/Dash";
import { ago, api, money, type HwModel, type Part, type PartCategory, type StockMovement } from "@/lib/api";
import { PickError, usePickList } from "@/lib/pick-list";
import { MOVEMENT_LABEL, PART_CATEGORIES, partCategoryLabel } from "@/lib/staff";

const signed = (n: number) => (n > 0 ? `+${n}` : String(n));

export default function Stock() {
  const { data, error, busy, run } = useStaffData<{ parts: Part[] }>("/api/admin/parts");
  const [editing, setEditing] = useState<Part | "new" | null>(null);
  const [adjusting, setAdjusting] = useState<Part | null>(null);
  const [logFor, setLogFor] = useState<Part | null>(null);

  return (
    <div className="stack">
      <div className="row between">
        <h1 style={{ margin: 0 }}>Stock</h1>
        <button className="btn small" onClick={() => setEditing("new")}>Add a part</button>
      </div>
      <p className="mute">
        Parts for new PCs only (consigned PCs are never stock). Available = on hand − reserved; a part is low when available is
        at or below its low level.
      </p>
      {data && error && <div className="error">{error}</div>}
      {editing && (
        <PartForm key={editing === "new" ? "new" : editing.id} part={editing === "new" ? null : editing} busy={busy}
          onCancel={() => setEditing(null)}
          onSave={async (body) => { if (await run(() => api.post("/api/admin/parts", body))) setEditing(null); }} />
      )}
      {!data ? <Loading error={error} /> : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Part</th><th>Category</th><th className="num">On hand</th><th className="num">Reserved</th>
                <th className="num">Available</th><th className="num">Low at</th><th>Status</th><th>Reorder hint</th><th></th>
              </tr>
            </thead>
            <tbody>
              {data.parts.map((p) => (
                <tr key={p.id} className={p.low ? "flag" : undefined}>
                  <td>{p.name}{p.sku && <div className="mute small">{p.sku}</div>}</td>
                  <td>{partCategoryLabel(p.category)}</td>
                  <td className="num">{p.on_hand}</td>
                  <td className="num">{p.reserved}</td>
                  <td className="num"><b>{p.available}</b></td>
                  <td className="num">{p.low_level}</td>
                  <td>{p.available < 0 ? <span className="tag bad">Short</span> : p.low ? <span className="tag warn">Low</span> : <span className="tag ok">OK</span>}</td>
                  <td className="small">
                    {p.reorder_hint ? (
                      <Link href={`/dashboard/new/purchase-orders?supplier=${p.reorder_hint.supplier_id}&part=${p.id}&qty=${p.reorder_hint.qty}&cost=${p.reorder_hint.price_cents}`}>
                        Order {p.reorder_hint.qty} from {p.reorder_hint.supplier} at {money(p.reorder_hint.price_cents)}
                      </Link>
                    ) : p.low ? <span className="mute">No supplier price</span> : null}
                  </td>
                  <td>
                    <div className="row" style={{ gap: 6, flexWrap: "nowrap" }}>
                      <button className="btn small ghost" onClick={() => setAdjusting(p)}>Adjust</button>
                      <button className="btn small ghost" onClick={() => setLogFor(p)}>Log</button>
                      <button className="btn small ghost" onClick={() => setEditing(p)}>Edit</button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {adjusting && (
        <AdjustDialog part={adjusting} busy={busy} onClose={() => setAdjusting(null)}
          onSave={async (delta, reason) => {
            if (await run(() => api.post(`/api/admin/parts/${adjusting.id}/adjust`, { delta, reason }))) setAdjusting(null);
          }} error={error} />
      )}
      {logFor && <LogDialog part={logFor} onClose={() => setLogFor(null)} />}
    </div>
  );
}

/** A modal <dialog>, opened on mount; Escape or the close button calls onClose. */
function Modal({ title, onClose, children }: { title: string; onClose: () => void; children: React.ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    ref.current?.showModal();
  }, []);
  return (
    <dialog ref={ref} onClose={onClose}>
      <div className="row between" style={{ marginBottom: 12 }}>
        <h3 style={{ margin: 0 }}>{title}</h3>
        <button className="btn small ghost" onClick={onClose}>Close</button>
      </div>
      {children}
    </dialog>
  );
}

function AdjustDialog({ part, busy, error, onClose, onSave }: {
  part: Part; busy: boolean; error: string; onClose: () => void; onSave: (delta: number, reason: string) => void;
}) {
  const [delta, setDelta] = useState("");
  const [reason, setReason] = useState("");
  const n = Number(delta);
  return (
    <Modal title={`Adjust ${part.name}`} onClose={onClose}>
      <form onSubmit={(e) => { e.preventDefault(); onSave(n, reason); }}>
        {error && <div className="error">{error}</div>}
        <p className="small mute">On hand now: {part.on_hand} · reserved {part.reserved}. Use a negative number to take parts out.</p>
        <label className="field"><span>Change (e.g. 2 or −1)</span>
          <input type="number" step={1} value={delta} onChange={(e) => setDelta(e.target.value)} required />
        </label>
        <label className="field"><span>Reason (kept in the stock log)</span>
          <input value={reason} onChange={(e) => setReason(e.target.value)} required maxLength={500} />
        </label>
        {delta !== "" && Number.isInteger(n) && n !== 0 && <p className="small">On hand becomes {part.on_hand + n}.</p>}
        <button className="btn" disabled={busy || !Number.isInteger(n) || n === 0}>Save adjustment</button>
      </form>
    </Modal>
  );
}

function LogDialog({ part, onClose }: { part: Part; onClose: () => void }) {
  const [log, setLog] = useState<StockMovement[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    api.get<{ log: StockMovement[] }>(`/api/admin/parts/${part.id}/log`).then((r) => setLog(r.log)).catch((e: Error) => setError(e.message));
  }, [part.id]);
  return (
    <Modal title={`Stock log · ${part.name}`} onClose={onClose}>
      {!log ? <Loading error={error} /> : log.length === 0 ? <p className="mute">No changes yet.</p> : (
        <div className="table-wrap" style={{ maxHeight: "60vh" }}>
          <table>
            <thead><tr><th>When</th><th>What</th><th className="num">On hand</th><th className="num">Reserved</th><th>Why</th></tr></thead>
            <tbody>
              {log.map((m) => (
                <tr key={m.id}>
                  <td className="small">{ago(m.created_at)}</td>
                  <td>{MOVEMENT_LABEL[m.kind] ?? m.kind}</td>
                  <td className="num">{m.d_on_hand ? signed(m.d_on_hand) : ""}</td>
                  <td className="num">{m.d_reserved ? signed(m.d_reserved) : ""}</td>
                  <td className="small">
                    {m.reason}
                    {m.shop_order_id && <> · order #{m.shop_order_id}</>}
                    {m.po_line_id && <> · PO line #{m.po_line_id}</>}
                    {m.user && <div className="mute">{m.user}</div>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Modal>
  );
}

type PartBody = { id?: number; name: string; category: PartCategory; hw_model_id: number | null; sku: string; low_level: number };

function PartForm({ part, busy, onSave, onCancel }: {
  part: Part | null; busy: boolean; onSave: (body: PartBody) => void; onCancel: () => void;
}) {
  const [f, setF] = useState({
    name: part?.name ?? "",
    category: part?.category ?? ("cpu" as PartCategory),
    hw_model_id: part?.hw_model_id ? String(part.hw_model_id) : "",
    sku: part?.sku ?? "",
    low_level: String(part?.low_level ?? 2),
  });
  const kind = f.category === "cpu" || f.category === "gpu" ? f.category : null;
  const { items: models, error: modelsError } = usePickList<HwModel>(kind && `/api/admin/hw-models?kind=${kind}`, "models");

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    onSave({
      ...(part ? { id: part.id } : {}),
      name: f.name,
      category: f.category,
      hw_model_id: kind && f.hw_model_id ? Number(f.hw_model_id) : null,
      sku: f.sku,
      low_level: Number(f.low_level) || 0,
    });
  };
  return (
    <form onSubmit={submit} className="card flat">
      <h3>{part ? `Edit ${part.name}` : "Add a part"}</h3>
      <div className="form-grid">
        <label className="field"><span>Name</span><input value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} required /></label>
        <label className="field"><span>Category</span>
          <select value={f.category} onChange={(e) => setF({ ...f, category: e.target.value as PartCategory, hw_model_id: "" })}>
            {PART_CATEGORIES.map(([k, label]) => <option key={k} value={k}>{label}</option>)}
          </select>
        </label>
        {kind && (
          <label className="field"><span>Hardware list model (for price references)</span>
            <select value={f.hw_model_id} onChange={(e) => setF({ ...f, hw_model_id: e.target.value })}>
              <option value="">None</option>
              {models.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
            </select>
            <PickError error={modelsError} />
          </label>
        )}
        <label className="field"><span>SKU (optional)</span><input value={f.sku} onChange={(e) => setF({ ...f, sku: e.target.value })} /></label>
        <label className="field"><span>Low level</span>
          <input type="number" min={0} step={1} value={f.low_level} onChange={(e) => setF({ ...f, low_level: e.target.value })} required />
        </label>
      </div>
      <p className="mute small">On hand changes only through purchase orders, builds and adjustments, so it isn&rsquo;t edited here.</p>
      <div className="row">
        <button className="btn" disabled={busy}>{part ? "Save part" : "Add part"}</button>
        <button type="button" className="btn ghost" onClick={onCancel}>Cancel</button>
      </div>
    </form>
  );
}
