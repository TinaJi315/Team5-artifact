"use client";

import Link from "next/link";
import { useState } from "react";
import { countBy, Loading, Tabs, useStaffData } from "@/components/Dash";
import StatusTag from "@/components/StatusTag";
import { ago, CATEGORY_LABEL, type Thread } from "@/lib/api";

// The one dashboard page that shows both sections: every thread is tagged with its category and, when linked,
// with which section the linked order or consignment belongs to.
const LINK_TAG: Record<string, string> = {
  shop_order: "New-PC order",
  used_order: "Second-hand order",
  consignment: "Consignment",
};

const TABS: [string, string][] = [["open", "Open"], ["contacted", "Contacted"], ["solved", "Solved"], ["", "All"]];

export default function SupportQueue() {
  const [cat, setCat] = useState("");
  const { data, error } = useStaffData<{ threads: Thread[] }>(`/api/support?category=${cat}`);
  const [tab, setTab] = useState("open");
  const counts = countBy(data?.threads ?? [], (t) => t.status);
  const rows = (data?.threads ?? []).filter((t) => !tab || t.status === tab);

  return (
    <div className="stack">
      <div className="row between">
        <h1 style={{ margin: 0 }}>Support queue</h1>
        <select value={cat} onChange={(e) => setCat(e.target.value)} style={{ width: "auto" }}>
          <option value="">All categories</option>
          {Object.entries(CATEGORY_LABEL).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
        </select>
      </div>
      <p className="mute">Open a thread to reply, mark the customer contacted, or pick the reply that solved it.</p>
      <Tabs tabs={TABS} value={tab} onChange={setTab} counts={counts} />
      {!data ? <Loading error={error} /> : rows.length === 0 ? <p className="mute">Nothing here.</p> : (
        <div className="card flat" style={{ padding: 0 }}>
          {rows.map((t) => (
            <Link key={t.id} href={`/support/${t.id}`} style={{ display: "block", padding: "12px 16px", borderBottom: "1px solid var(--line)", color: "inherit", textDecoration: "none" }}>
              <div className="row">
                <b>{t.title}</b>
                <StatusTag status={t.status} />
                <span className="tag">{CATEGORY_LABEL[t.category] ?? t.category}</span>
                {t.link && <span className="tag accent">{LINK_TAG[t.link.type]} #{t.link.id}</span>}
              </div>
              <div className="mute small">
                {t.author}{t.author_email ? ` (${t.author_email})` : ""} · {t.replies} {t.replies === 1 ? "reply" : "replies"} · updated {ago(t.updated_at)}
              </div>
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}
