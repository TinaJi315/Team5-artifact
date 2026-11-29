"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import StatusTag from "@/components/StatusTag";
import PostGate from "@/components/PostGate";
import RulesGate, { RulesList } from "@/components/ForumRules";
import { CATEGORY_LABEL, ago, api, type Thread } from "@/lib/api";

function List() {
  const [threads, setThreads] = useState<Thread[] | null>(null);
  const [q, setQ] = useState("");
  const [cat, setCat] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    const t = setTimeout(() => {
      api
        .get<{ threads: Thread[] }>(`/api/support?q=${encodeURIComponent(q)}&category=${cat}`)
        .then((r) => {
          setThreads(r.threads);
          setError("");
        })
        .catch((e) => setError(e.message));
    }, 200);
    return () => clearTimeout(t);
  }, [q, cat]);

  return (
    <div className="page stack">
      <div className="row between">
        <h1 style={{ margin: 0 }}>Support</h1>
        <PostGate next="/support/new"><Link href="/support/new" className="btn">Ask a question</Link></PostGate>
      </div>
      <p className="mute">Search first: someone may already have the fix. Warranty, order and consignment questions go here too.</p>
      <details>
        <summary className="small">Forum rules</summary>
        <div className="card flat" style={{ marginTop: 10 }}><RulesList /></div>
      </details>
      <div className="row">
        <input placeholder="Search problems and fixes…" value={q} onChange={(e) => setQ(e.target.value)} style={{ flex: 1, minWidth: 200 }} />
        <select value={cat} onChange={(e) => setCat(e.target.value)} style={{ width: "auto" }}>
          <option value="">All</option>
          {Object.entries(CATEGORY_LABEL).map(([k, v]) => (
            <option key={k} value={k}>{v}</option>
          ))}
        </select>
      </div>
      {error && <div className="error">{error}</div>}
      {!threads && !error && <p className="mute">Loading…</p>}
      {threads && (
        <div className="card flat" style={{ padding: 0 }}>
          {threads.map((t) => (
            <Link key={t.id} href={`/support/${t.id}`} style={{ display: "block", padding: "14px 18px", borderBottom: "1px solid var(--line)", color: "inherit", textDecoration: "none" }}>
              <div className="row">
                <b>{t.title}</b>
                <StatusTag status={t.status} />
                <span className="tag">{CATEGORY_LABEL[t.category] ?? t.category}</span>
              </div>
              <div className="mute small">
                {t.author} · {t.replies} {t.replies === 1 ? "reply" : "replies"} · updated {ago(t.updated_at)}
              </div>
            </Link>
          ))}
          {threads.length === 0 && <p className="mute" style={{ padding: 18, margin: 0 }}>Nothing found.</p>}
        </div>
      )}
    </div>
  );
}

export default function Page() {
  return (
    <RulesGate>
      <List />
    </RulesGate>
  );
}
