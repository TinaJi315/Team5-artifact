"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { PageLoading } from "@/components/Loading";
import { api } from "@/lib/api";
import { useMe } from "@/lib/me";

// The support forum's rules. A signed-in account must agree once before it sees the forum and can post;
// people who aren't signed in read the forum without it, since they can't post anyway.

export const FORUM_RULES: { title: string; text: string }[] = [
  { title: "Be polite", text: "Treat everyone with respect, including other owners and our staff. No insults, threats or harassment." },
  { title: "No hate", text: "Nothing that attacks people for who they are: race, religion, gender, sexuality, disability or where they're from." },
  { title: "Stay on topic", text: "Post about our PCs, your orders, warranty and selling with us. One problem per thread." },
  { title: "Keep private things private", text: "Don't post your phone number, address or payment details, or anyone else's. Link an order instead: only our staff can see it." },
  { title: "No ads or spam", text: "No advertising, links to other shops, or offers to buy or sell outside our second-hand market." },
  { title: "Be honest", text: "Describe problems as they happened, and don't pretend to be our staff or someone else." },
  { title: "Search first", text: "Someone may already have the fix. When something works for you, say so: it helps the next person." },
];

export function RulesList() {
  return (
    <ol className="stack" style={{ paddingLeft: 20, margin: 0 }}>
      {FORUM_RULES.map((r) => (
        <li key={r.title}>
          <b>{r.title}.</b> <span className="mute">{r.text}</span>
        </li>
      ))}
    </ol>
  );
}

/** Shows the children once a signed-in account has agreed to the rules; before that, the rules and an "I agree" button. */
export default function RulesGate({ children }: { children: React.ReactNode }) {
  const { user, forum_rules_accepted, loading, refresh } = useMe();
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  if (loading) return <PageLoading />;
  if (!user || forum_rules_accepted) return <>{children}</>;

  async function agree() {
    setBusy(true);
    setError("");
    try {
      await api.post("/api/me/forum-rules");
      await refresh();
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  }
  return (
    <div className="page narrow stack">
      <h1 style={{ margin: 0 }}>Before you join the forum</h1>
      <p className="mute" style={{ margin: 0 }}>The support forum is shared by every owner. Please agree to these rules to continue.</p>
      <div className="card stack">
        <RulesList />
        <p className="mute small" style={{ margin: 0 }}>Posts that break these rules may be removed.</p>
      </div>
      {error && <div className="error">{error}</div>}
      <div className="row">
        <button className="btn" onClick={agree} disabled={busy}>{busy ? "Saving…" : "I agree"}</button>
        <button className="btn ghost" onClick={() => router.push("/")}>Not now</button>
      </div>
    </div>
  );
}
