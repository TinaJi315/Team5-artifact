"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { Suspense, useState } from "react";
import { Loading, useStaffData } from "@/components/Dash";
import StatusTag from "@/components/StatusTag";
import { api, date, money, type PurchaseOrder } from "@/lib/api";


function Detail() {
  const { id } = useParams<{ id: string }>();
  const { data: po, error, busy, run } = useStaffData<PurchaseOrder>(`/api/admin/purchase-orders/${id}`);
  const [qty, setQty] = useState<Record<number, string>>({});

  if (!po) return <Loading error={error} />;

  const receivable = po.status === "ordered";
  const receive = async () => {
    const lines = Object.entries(qty)
      .map(([line_id, q]) => ({ line_id: Number(line_id), qty: Number(q) }))
      .filter((l) => l.qty > 0);
    if (!lines.length) return alert("Enter how many arrived on at least one line.");
    if (await run(() => api.post(`/api/admin/purchase-orders/${po.id}/receive`, { lines }))) setQty({});
  };
  const receiveAll = () =>
    setQty(Object.fromEntries(po.lines.filter((l) => l.qty_received < l.qty).map((l) => [l.id, String(l.qty - l.qty_received)])));
  const setStatus = (status: "ordered" | "cancelled") => {
    if (status === "cancelled" && !confirm("Cancel this purchase order?")) return;
    run(() => api.post(`/api/admin/purchase-orders/${po.id}/status`, { status }));
  };

  return (
    <div className="stack">
      <p className="small"><Link href="/dashboard/new/purchase-orders">← Purchase orders</Link></p>
      <div className="row between">
        <h1 style={{ margin: 0 }}>PO #{po.id} · {po.supplier}</h1>
        <StatusTag status={po.status} />
      </div>
      <p className="mute small">
        Created {date(po.created_at)} · ordered {date(po.ordered_at)} · received {date(po.received_at)}
        {po.note && <><br />{po.note}</>}
      </p>
      {error && <div className="error">{error}</div>}

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Part</th><th className="num">Qty</th><th className="num">Unit cost</th><th className="num">Line total</th>
              <th className="num">Received</th>{receivable && <th className="num">Arrived now</th>}
            </tr>
          </thead>
          <tbody>
            {po.lines.map((l) => {
              const left = l.qty - l.qty_received;
              return (
                <tr key={l.id}>
                  <td>{l.part}</td>
                  <td className="num">{l.qty}</td>
                  <td className="num">{money(l.unit_cost_cents)}</td>
                  <td className="num">{money(l.qty * l.unit_cost_cents)}</td>
                  <td className="num">{l.qty_received} / {l.qty}</td>
                  {receivable && (
                    <td className="num">
                      {left > 0 ? (
                        <input type="number" min={0} max={left} step={1} value={qty[l.id] ?? ""} placeholder={`up to ${left}`}
                          onChange={(e) => setQty({ ...qty, [l.id]: e.target.value })} style={{ width: 100 }} aria-label={`Arrived now: ${l.part}`} />
                      ) : <span className="tag ok">Complete</span>}
                    </td>
                  )}
                </tr>
              );
            })}
            <tr><td colSpan={3}><b>Total</b></td><td className="num"><b>{money(po.total_cents)}</b></td><td colSpan={receivable ? 2 : 1}></td></tr>
          </tbody>
        </table>
      </div>

      <div className="row">
        {po.status === "draft" && <button className="btn" disabled={busy} onClick={() => setStatus("ordered")}>Mark ordered</button>}
        {receivable && (
          <>
            <button className="btn" disabled={busy} onClick={receive}>Receive</button>
            <button className="btn ghost" disabled={busy} onClick={receiveAll}>Fill in everything left</button>
          </>
        )}
        {(po.status === "draft" || po.status === "ordered") && (
          <button className="btn ghost" disabled={busy} onClick={() => setStatus("cancelled")}>Cancel PO</button>
        )}
      </div>
      {receivable && <p className="mute small">Receiving adds the parts to stock on hand. The PO is marked received once every line is complete.</p>}
    </div>
  );
}

export default function PurchaseOrderPage() {
  return <Suspense fallback={<Loading />}><Detail /></Suspense>;
}
