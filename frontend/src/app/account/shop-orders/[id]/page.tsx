"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useState } from "react";
import { Loading, PageLoading } from "@/components/Loading";
import ShipAddress from "@/components/ShipAddress";
import StatusTag from "@/components/StatusTag";
import Timeline, { SHOP_STEPS } from "@/components/Timeline";
import { api, money, type ShopOrder } from "@/lib/api";
import { useMe } from "@/lib/me";

function Inner() {
  const { id } = useParams<{ id: string }>();
  const { user, loading } = useMe();
  const [o, setO] = useState<ShopOrder | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      setO(await api.get<ShopOrder>(`/api/shop-orders/${id}`));
    } catch (e) {
      setError((e as Error).message);
    }
  }, [id]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- fetch once the session is known
    if (user) load();
  }, [user, load]);

  if (loading) return <PageLoading />;
  if (!user) return <div className="page narrow"><p><Link href={`/login?next=/account/shop-orders/${id}`}>Log in</Link> to see this.</p></div>;
  if (!o) return <div className="page narrow"><Loading error={error} /></div>;

  return (
    <div className="page narrow">
      <p className="small"><Link href="/account">← Account</Link></p>
      <div className="row between"><h1>{o.product}</h1><StatusTag status={o.status} /></div>
      <p className="mute">Order #{o.id} · {money(o.price_cents)}</p>
      {error && <div className="error">{error}</div>}

      <div className="stack">
        <Timeline steps={SHOP_STEPS} status={o.status} events={o.events} />

        {o.tracking_number && <div className="notice">{o.carrier || "Carrier"}: {o.tracking_number}</div>}

        <div className="card flat">
          <h3>Ship to</h3>
          <ShipAddress ship={o.ship} />
        </div>
        <p className="small">Problem with this order? <Link href="/support">Contact support</Link>.</p>
      </div>
    </div>
  );
}

export default function ShopOrderPage() {
  return <Suspense fallback={<PageLoading />}><Inner /></Suspense>;
}
