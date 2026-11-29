"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Tabs } from "@/components/Dash";
import { PageLoading } from "@/components/Loading";
import StatusTag, { statusLabel } from "@/components/StatusTag";
import { ago, api, money, storage, type BuyTicket, type Consignment, type Notification, type ShopOrder, type UsedOrder } from "@/lib/api";
import { useLogout, useMe } from "@/lib/me";

type Tab = "shop" | "used" | "tickets" | "consignments" | "notifications";
const TABS: [Tab, string][] = [
  ["shop", "Shop orders"],
  ["used", "Used orders"],
  ["tickets", "Buy tickets"],
  ["consignments", "Consignments"],
  ["notifications", "Notifications"],
];

type Data = {
  shop: ShopOrder[];
  used: UsedOrder[];
  tickets: BuyTicket[];
  consignments: Consignment[];
  notifications: Notification[];
};

function notificationText(n: Notification) {
  const p = n.payload;
  const status = typeof p.status === "string" ? statusLabel(p.status) : "";
  switch (n.kind) {
    case "shop_order":
      return `Order #${p.order_id} (${p.product ?? "PC"}): ${status}`;
    case "used_order":
      return `Used order #${p.order_id}: ${status}`;
    case "consignment":
      return `Consignment #${p.consignment_id}: ${status}`;
    case "ticket_match":
      return `New match for your buy ticket: ${p.title ?? ""}`;
    default:
      return n.kind.replace(/_/g, " ");
  }
}

function notificationHref(n: Notification) {
  const p = n.payload;
  switch (n.kind) {
    case "shop_order": return `/account/shop-orders/${p.order_id}`;
    case "used_order": return `/account/used-orders/${p.order_id}`;
    case "consignment": return `/account/consignments/${p.consignment_id}`;
    case "ticket_match": return `/used/tickets/${p.ticket_id}`;
  }
  return null;
}

function Empty({ children }: { children: React.ReactNode }) {
  return <p className="mute">{children}</p>;
}

export default function AccountPage() {
  const { user, loading, refresh } = useMe();
  const logout = useLogout();
  const [tab, setTab] = useState<Tab>("shop");
  const [data, setData] = useState<Data | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const [shop, used, tickets, consignments, notifications] = await Promise.all([
        api.get<{ orders: ShopOrder[] }>("/api/shop-orders"),
        api.get<{ orders: UsedOrder[] }>("/api/used-orders"),
        api.get<{ tickets: BuyTicket[] }>("/api/used/tickets"),
        api.get<{ consignments: Consignment[] }>("/api/consignments"),
        api.get<{ notifications: Notification[] }>("/api/notifications"),
      ]);
      setData({
        shop: shop.orders,
        used: used.orders,
        tickets: tickets.tickets,
        consignments: consignments.consignments,
        notifications: notifications.notifications,
      });
    } catch (e) {
      setError((e as Error).message);
    }
  }, []);

  // Keyed on the user id: refresh() hands back a new user object, which shouldn't refetch everything.
  const uid = user?.id;
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- fetch once the session is known
    if (uid) load();
  }, [uid, load]);

  // Opening the notifications tab marks everything read (the list keeps its unread styling until reload).
  const openTab = async (t: Tab) => {
    setTab(t);
    if (t === "notifications" && data?.notifications.some((n) => !n.read)) {
      await api.post("/api/notifications/read").catch(() => {});
      await refresh();
    }
  };

  if (loading) return <PageLoading />;
  if (!user)
    return (
      <div className="page narrow">
        <h1>Account</h1>
        <p><Link href="/login?next=/account">Log in</Link> to see your orders.</p>
      </div>
    );

  const unread = data?.notifications.filter((n) => !n.read).length ?? 0;

  return (
    <div className="page narrow">
      <div className="row between">
        <h1>Account</h1>
        <button className="btn ghost small" onClick={logout}>Log out</button>
      </div>
      <p className="mute">{user.display_name} · {user.email}</p>
      <Tabs tabs={TABS} value={tab} onChange={(t) => openTab(t as Tab)} counts={{ notifications: unread }} />
      {error && <div className="error">{error}</div>}
      {!data && !error && <p className="mute">Loading…</p>}
      {data && (
        <div className="stack">
          {tab === "shop" && (data.shop.length ? data.shop.map((o) => (
            <Link key={o.id} href={`/account/shop-orders/${o.id}`} className="card flat list-row">
              <span><strong>{o.product}</strong> <span className="mute small">#{o.id} · {ago(o.created_at)}</span></span>
              <span className="row"><span>{money(o.price_cents)}</span><StatusTag status={o.status} /></span>
            </Link>
          )) : <Empty>No orders yet. <Link href="/new">Browse new PCs</Link>.</Empty>)}

          {tab === "used" && (data.used.length ? data.used.map((o) => (
            <Link key={o.id} href={`/account/used-orders/${o.id}`} className="card flat list-row">
              <span><strong>{o.title}</strong> <span className="mute small">#{o.id} · {ago(o.created_at)}</span></span>
              <span className="row"><span>{money(o.price_cents)}</span><StatusTag status={o.status} /></span>
            </Link>
          )) : <Empty>No used orders yet. <Link href="/used">Find a second-hand PC</Link>.</Empty>)}

          {tab === "tickets" && (data.tickets.length ? data.tickets.map((t) => (
            <Link key={t.id} href={`/used/tickets/${t.id}`} className="card flat list-row">
              <span>
                <strong>{t.min_cpu} · {t.min_gpu}</strong>{" "}
                <span className="mute small">{t.min_ram_gb}GB RAM · {storage(t.min_storage_gb)} storage · up to {money(t.max_cents, { whole: true })}</span>
              </span>
              <span className="row"><span className="mute small">{t.matches} {t.matches === 1 ? "match" : "matches"}</span><StatusTag status={t.status} /></span>
            </Link>
          )) : <Empty>No buy tickets. Tell us what you want on the <Link href="/used">second-hand page</Link>.</Empty>)}

          {tab === "consignments" && (data.consignments.length ? data.consignments.map((c) => (
            <Link key={c.id} href={`/account/consignments/${c.id}`} className="card flat list-row">
              <span>
                <strong>{c.cpu_name && c.gpu_name ? `${c.cpu_name} · ${c.gpu_name}` : `Consignment #${c.id}`}</strong>{" "}
                <span className="mute small">#{c.id} · {ago(c.created_at)}</span>
              </span>
              <span className="row">{c.price_cents != null && <span>{money(c.price_cents)}</span>}<StatusTag status={c.status} /></span>
            </Link>
          )) : <Empty>Nothing consigned. <Link href="/used/sell">Sell yours</Link>.</Empty>)}

          {tab === "notifications" && (data.notifications.length ? data.notifications.map((n) => {
            const href = notificationHref(n);
            const body = (
              <>
                <span>{notificationText(n)}</span>
                <span className="mute small">{ago(n.created_at)}</span>
              </>
            );
            const cls = `card flat list-row${n.read ? "" : " unread"}`;
            return href ? <Link key={n.id} href={href} className={cls}>{body}</Link> : <div key={n.id} className={cls}>{body}</div>;
          }) : <Empty>No notifications.</Empty>)}
        </div>
      )}
    </div>
  );
}
