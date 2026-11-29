"use client";

import Link from "next/link";
import { PageLoading } from "@/components/Loading";
import { useMe } from "@/lib/me";

// Anyone can read the support forum; posting needs an account. Shows the children to signed-in people,
// and a log-in link to everyone else: a one-line prompt in place, or with `page` (the "Ask a question" page)
// a whole page that points back to the forum.
export default function PostGate({ next, page, children }: { next: string; page?: boolean; children: React.ReactNode }) {
  const { user, loading } = useMe();
  if (loading) return page ? <PageLoading /> : null;
  if (!user)
    return page ? (
      <div className="page narrow">
        <h1>Support</h1>
        <p><Link href={`/login?next=${next}`}>Log in</Link> to ask a question. Anyone can <Link href="/support">read the forum</Link>.</p>
      </div>
    ) : (
      <p className="mute small" style={{ margin: 0 }}>
        <Link href={`/login?next=${encodeURIComponent(next)}`}>Log in</Link> to post.
      </p>
    );
  return <>{children}</>;
}
