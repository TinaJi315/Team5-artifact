"use client";

import Link from "next/link";
import { useState } from "react";
import { Loading, Tabs, useStaffData } from "@/components/Dash";
import { statusLabel } from "@/components/StatusTag";
import { api, date, money, type Payout } from "@/lib/api";

export default function Payouts() {
  const [tab, setTab] = useState("sold");
  return (
    <div className="stack">
      <h1>Payouts</h1>
      <p className="mute">
        A seller&rsquo;s payout is held until the guarantee after delivery is over and no return is open. Recording it is a
        record only: no money moves here.
      </p>
      <Tabs tabs={[["sold", "Sold (held or payable)"], ["payout_recorded", "Paid out"]]} value={tab} onChange={setTab} />
      <PayoutTable key={tab} status={tab} />
    </div>
  );
}

function PayoutTable({ status }: { status: string }) {
  const { data, error, busy, run } = useStaffData<{ payouts: Payout[] }>(`/api/admin/payouts?status=${status}`);
  if (!data) return <Loading error={error} />;
  if (!data.payouts.length) return <p className="mute">Nothing here.</p>;
  return (
    <>
      {error && <div className="error">{error}</div>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>PC</th><th>Seller</th><th className="num">Sold for</th><th className="num">Fee</th><th className="num">Payout</th>
              <th>Delivered</th><th>{status === "sold" ? "Payable from" : "Recorded"}</th><th></th>
            </tr>
          </thead>
          <tbody>
            {data.payouts.map((p) => (
              <tr key={p.consignment_id}>
                <td>
                  <Link href={`/dashboard/used/consignments/${p.consignment_id}`}>#{p.consignment_id}</Link> {p.title}
                  {p.order_id && <div className="mute small">Order #{p.order_id} · {p.order_status && statusLabel(p.order_status)}</div>}
                </td>
                <td>{p.seller_name}<div className="mute small">{p.seller_email}</div></td>
                <td className="num">{money(p.final_cents)}</td>
                <td className="num">{money(p.fee_cents)} <span className="mute small">({p.fee_percent}%)</span></td>
                <td className="num"><b>{money(p.payout_cents)}</b></td>
                <td>{date(p.delivered_at)}</td>
                <td>{status === "sold" ? date(p.payable_from) : date(p.payout_recorded_at)}</td>
                <td>
                  {status === "sold" && (p.payable ? (
                    <button className="btn small" disabled={busy}
                      onClick={() => confirm(`Record a payout of ${money(p.payout_cents)} to ${p.seller_name}?`) &&
                        run(() => api.post(`/api/admin/consignments/${p.consignment_id}/payout`))}>
                      Record payout
                    </button>
                  ) : (
                    <span className="tag warn">{p.open_return ? "Return open" : "Held"}</span>
                  ))}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
