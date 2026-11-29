"use client";

import Link from "next/link";
import { use, useCallback, useEffect, useState } from "react";
import { Loading } from "@/components/Loading";
import PostGate from "@/components/PostGate";
import StatusTag, { statusLabel } from "@/components/StatusTag";
import { CATEGORY_LABEL, ago, api, isStaff, type Thread } from "@/lib/api";
import { useMe } from "@/lib/me";

const LINK_LABEL = { shop_order: "Shop order", used_order: "Used order", consignment: "Consignment" };

export default function ThreadPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const { user, store_name } = useMe();
  const staff = isStaff(user);
  const [t, setT] = useState<Thread | null>(null);
  const [body, setBody] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    api.get<Thread>(`/api/support/${id}`).then(setT).catch((e) => setError(e.message));
  }, [id]);
  useEffect(load, [load]);

  async function run(fn: () => Promise<unknown>) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await fn();
      load();
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function reply(e: React.FormEvent) {
    e.preventDefault();
    await run(async () => {
      await api.post(`/api/support/${id}/replies`, { body });
      setBody("");
    });
  }

  const setStatus = (status: Thread["status"], solved_reply_id?: number) =>
    run(() => api.post(`/api/support/${id}/status`, { status, solved_reply_id }));

  if (!t) return <div className="page narrow"><Loading error={error} /></div>;
  const solved = t.reply_list?.find((r) => r.id === t.solved_reply_id);

  return (
    <div className="page narrow stack">
      <Link href="/support">← Support</Link>
      <div className="row">
        <h1 style={{ margin: 0 }}>{t.title}</h1>
        <StatusTag status={t.status} />
      </div>
      <div className="mute small">
        {CATEGORY_LABEL[t.category] ?? t.category} · {t.author} · {ago(t.created_at)}
      </div>

      {solved && (
        <div className="card" style={{ borderColor: "var(--ok)" }}>
          <span className="tag ok">The solution</span>
          <p style={{ whiteSpace: "pre-wrap", marginTop: 8 }}>{solved.body}</p>
          <div className="mute small">— {solved.author}{solved.is_staff ? ` (${store_name})` : ""}</div>
        </div>
      )}

      <div className="card">
        <p style={{ whiteSpace: "pre-wrap", margin: 0 }}>{t.body}</p>
      </div>

      {staff && (
        <div className="card flat" style={{ background: "var(--surface-2)" }}>
          <b>Staff</b>
          {t.author_email && <div className="small" style={{ marginTop: 6 }}>Author email: {t.author_email}</div>}
          <div className="small" style={{ marginTop: 6 }}>
            {t.link ? (
              <>Linked: {LINK_LABEL[t.link.type]} #{t.link.id} · {t.link.summary} · {statusLabel(t.link.status)}</>
            ) : (
              <span className="mute">No order or consignment linked.</span>
            )}
          </div>
          <div className="row" style={{ marginTop: 10 }}>
            <button className="btn small ghost" disabled={busy} onClick={() => setStatus("contacted")}>Mark contacted</button>
            <button className="btn small ghost" disabled={busy} onClick={() => setStatus("open")}>Reopen</button>
          </div>
          <div className="small mute" style={{ marginTop: 6 }}>
            After you fix it, post what the fix was below, then press &ldquo;Mark as solution&rdquo; on that reply.
          </div>
        </div>
      )}

      {t.reply_list?.map((r) => (
        <div key={r.id} className="card flat" style={r.id === t.solved_reply_id ? { borderColor: "var(--ok)" } : undefined}>
          <div className="row">
            <b>{r.author}</b>
            {r.is_staff && <span className="tag accent">Staff</span>}
            {r.id === t.solved_reply_id && <span className="tag ok">Solution</span>}
            <span className="mute small">{ago(r.created_at)}</span>
            <span className="spacer" />
            {staff && r.id !== t.solved_reply_id && (
              <button className="btn small secondary" disabled={busy} onClick={() => setStatus("solved", r.id)}>Mark as solution</button>
            )}
          </div>
          <p style={{ whiteSpace: "pre-wrap", margin: "6px 0 0" }}>{r.body}</p>
        </div>
      ))}

      {error && <div className="error">{error}</div>}
      <PostGate next={`/support/${id}`}>
        <form onSubmit={reply} className="card stack">
          <textarea value={body} onChange={(e) => setBody(e.target.value)} placeholder={staff ? `Reply as ${store_name}…` : "Add details or say what worked…"} required maxLength={10000} />
          <button className="btn" disabled={busy}>Reply</button>
        </form>
      </PostGate>
    </div>
  );
}
