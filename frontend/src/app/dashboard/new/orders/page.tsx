"use client";

import { useState } from "react";
import { countBy, Loading, OrderActions, Tabs, useStaffData } from "@/components/Dash";
import ShipAddress from "@/components/ShipAddress";
import StatusTag from "@/components/StatusTag";
import { ago, api, money, type ShopOrder } from "@/lib/api";
import { SHOP_ORDER_NEXT } from "@/lib/staff";

const TABS: [string, string][] = [
  ["placed", "Placed"],
  ["building", "Building"],
  ["shipped", "Shipped"],
  ["delivered", "Delivered"],
  ["cancelled", "Cancelled"],
];

export default function ShopOrders() {
  const { data, error, busy, run } = useStaffData<{ orders: ShopOrder[] }>("/api/admin/shop-orders");
  const [tab, setTab] = useState("placed");
  const counts = countBy(data?.orders ?? [], (o) => o.status);
  const rows = data?.orders.filter((o) => o.status === tab) ?? [];

  return (
    <div className="stack">
      <h1>Orders</h1>
      <p className="mute">
        New-PC orders. Placing an order reserves its parts; starting the build takes them out of stock and needs every part on
        hand. Cancelling before the build releases the reservation.
      </p>
      <Tabs tabs={TABS} value={tab} onChange={setTab} counts={counts} />
      {data && error && <div className="error">{error}</div>}
      {!data ? <Loading error={error} /> : rows.length === 0 ? <p className="mute">Nothing here.</p> : rows.map((o) => (
        <div key={o.id} className="card flat stack">
          <div className="row between">
            <span>
              <b>#{o.id} {o.product}</b> <span className="mute small">{o.customer} · {ago(o.created_at)}</span>{" "}
              {o.waiting_on_parts && <span className="tag warn">Waiting on parts</span>}
            </span>
            <span className="row"><span>{money(o.price_cents)}</span><StatusTag status={o.status} /></span>
          </div>
          <div className="small">
            <ShipAddress ship={o.ship} inline />
            {o.tracking_number && <> · {o.carrier} {o.tracking_number}</>}
          </div>
          <OrderActions
            next={SHOP_ORDER_NEXT[o.status] ?? []}
            busy={busy}
            onMove={(status, extra) => run(() => api.post(`/api/admin/shop-orders/${o.id}/status`, { status, ...extra }))}
          />
        </div>
      ))}
    </div>
  );
}
