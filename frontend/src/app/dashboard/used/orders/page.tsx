"use client";

import Link from "next/link";
import { useState } from "react";
import { countBy, Loading, OrderActions, Tabs, useStaffData } from "@/components/Dash";
import ShipAddress from "@/components/ShipAddress";
import StatusTag from "@/components/StatusTag";
import { ago, api, date, money, type UsedOrder } from "@/lib/api";
import { USED_ORDER_STAFF_NEXT } from "@/lib/staff";

const TABS: [string, string][] = [
  ["placed", "Placed"],
  ["shipped", "Shipped"],
  ["delivered", "Delivered"],
  ["return_requested", "Return requested"],
  ["return_approved", "Return approved"],
  ["returned", "Returned"],
  ["cancelled", "Cancelled"],
];

export default function UsedOrders() {
  const { data, error, busy, run } = useStaffData<{ orders: UsedOrder[] }>("/api/admin/used-orders");
  const [tab, setTab] = useState("placed");
  const counts = countBy(data?.orders ?? [], (o) => o.status);
  const rows = data?.orders.filter((o) => o.status === tab) ?? [];

  return (
    <div className="stack">
      <h1>Used orders</h1>
      <p className="mute">Orders for consigned PCs. Delivered marks the consignment sold; cancelling puts the listing back on sale.</p>
      <Tabs tabs={TABS} value={tab} onChange={setTab} counts={counts} />
      {data && error && <div className="error">{error}</div>}
      {!data ? <Loading error={error} /> : rows.length === 0 ? <p className="mute">Nothing here.</p> : rows.map((o) => (
        <div key={o.id} className="card flat stack">
          <div className="row between">
            <span>
              <b>#{o.id} {o.title}</b>{" "}
              <span className="mute small">
                {o.customer} · {ago(o.created_at)} · <Link href={`/dashboard/used/consignments/${o.consignment_id}`}>consignment #{o.consignment_id}</Link>
              </span>
            </span>
            <span className="row"><span>{money(o.price_cents)}</span><StatusTag status={o.status} /></span>
          </div>
          <div className="small">
            <ShipAddress ship={o.ship} inline />
            {o.tracking_number && <> · {o.carrier} {o.tracking_number}</>}
            {o.return_deadline && <> · returns until {date(o.return_deadline)}</>}
          </div>
          {o.return && (
            <div className="small">
              Return: {o.return.reason} <Link href="/dashboard/used/returns">See returns</Link>
            </div>
          )}
          <OrderActions
            next={USED_ORDER_STAFF_NEXT[o.status] ?? []}
            busy={busy}
            onMove={(status, extra) => run(() => api.post(`/api/admin/used-orders/${o.id}/status`, { status, ...extra }))}
          />
        </div>
      ))}
    </div>
  );
}
