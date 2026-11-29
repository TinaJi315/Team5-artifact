"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import RulesGate from "@/components/ForumRules";
import PostGate from "@/components/PostGate";
import { statusLabel } from "@/components/StatusTag";
import { CATEGORY_LABEL, api, type Consignment, type ShopOrder, type UsedOrder } from "@/lib/api";

type LinkOpt = { value: string; label: string };

function NewThread() {
  const router = useRouter();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [links, setLinks] = useState<LinkOpt[]>([]);

  useEffect(() => {
    Promise.all([
      api.get<{ orders: ShopOrder[] }>("/api/shop-orders"),
      api.get<{ orders: UsedOrder[] }>("/api/used-orders"),
      api.get<{ consignments: Consignment[] }>("/api/consignments"),
    ])
      .then(([s, u, c]) =>
        setLinks([
          ...s.orders.map((o) => ({ value: `shop_order_id:${o.id}`, label: `Order #${o.id}: ${o.product} (${statusLabel(o.status)})` })),
          ...u.orders.map((o) => ({ value: `used_order_id:${o.id}`, label: `Used order #${o.id}: ${o.title} (${statusLabel(o.status)})` })),
          ...c.consignments.map((x) => ({ value: `consignment_id:${x.id}`, label: `Consignment #${x.id} (${statusLabel(x.status)})` })),
        ]),
      )
      .catch(() => setLinks([])); // the picker is optional
  }, []);

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (busy) return;
    const f = new FormData(e.currentTarget);
    const payload: Record<string, unknown> = { category: f.get("category"), title: f.get("title"), body: f.get("body") };
    const link = String(f.get("link") ?? "");
    if (link) {
      const [key, id] = link.split(":");
      payload[key] = Number(id);
    }
    setBusy(true);
    setError("");
    try {
      const { id } = await api.post<{ id: number }>("/api/support", payload);
      router.push(`/support/${id}`);
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  }
  return (
    <div className="page narrow">
      <h1>Ask a question</h1>
      <form className="card" onSubmit={submit}>
        {error && <div className="error">{error}</div>}
        <label className="field">
          <span>Type</span>
          <select name="category" defaultValue="tech">
            {Object.entries(CATEGORY_LABEL).map(([k, v]) => (
              <option key={k} value={k}>{v}</option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>About one of my orders or consignments (optional)</span>
          <select name="link" defaultValue="">
            <option value="">None</option>
            {links.map((l) => (
              <option key={l.value} value={l.value}>{l.label}</option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Title: what&apos;s wrong, in one line</span>
          <input name="title" required minLength={5} maxLength={150} placeholder="e.g. Black screen after Windows update" />
        </label>
        <label className="field">
          <span>What happens, and what you&apos;ve tried</span>
          <textarea name="body" required maxLength={10000} />
        </label>
        <div className="notice" style={{ marginBottom: 14 }}>
          This post is visible to other customers. Don&apos;t include your phone number or address. If you link an order, only our staff can see which one.
        </div>
        <button className="btn" disabled={busy}>{busy ? "Posting…" : "Post"}</button>
      </form>
    </div>
  );
}

export default function Page() {
  return (
    <PostGate next="/support/new" page>
      <RulesGate>
        <NewThread />
      </RulesGate>
    </PostGate>
  );
}
