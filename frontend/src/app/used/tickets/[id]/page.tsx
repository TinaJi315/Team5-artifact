"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useState } from "react";
import ListingCard from "@/components/ListingCard";
import { PageLoading } from "@/components/Loading";
import StatusTag from "@/components/StatusTag";
import { api, money, storage, type BuyTicket, type UsedListing } from "@/lib/api";
import { useMe } from "@/lib/me";

function Inner() {
  const { id } = useParams<{ id: string }>();
  const { user, loading } = useMe();
  const [ticket, setTicket] = useState<BuyTicket | null>(null);
  const [matches, setMatches] = useState<UsedListing[] | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const [t, m] = await Promise.all([
        api.get<{ tickets: BuyTicket[] }>("/api/used/tickets"),
        api.get<{ listings: UsedListing[] }>(`/api/used/tickets/${id}/matches`),
      ]);
      const mine = t.tickets.find((x) => String(x.id) === id);
      if (!mine) throw new Error("Ticket not found");
      setTicket(mine);
      setMatches(m.listings);
    } catch (e) {
      setError((e as Error).message);
    }
  }, [id]);

  const uid = user?.id; // not the user object: it changes identity on every session refresh
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- fetch once the session is known
    if (uid) load();
  }, [uid, load]);

  const close = async () => {
    try {
      await api.post(`/api/used/tickets/${id}/close`);
      await load();
    } catch (e) {
      setError((e as Error).message);
    }
  };

  if (loading) return <PageLoading />;
  if (!user) return <div className="page narrow"><p><Link href={`/login?next=/used/tickets/${id}`}>Log in</Link> to see your ticket.</p></div>;

  return (
    <div className="page">
      <p className="small"><Link href="/account">← Account</Link></p>
      <h1>Buy ticket #{id}</h1>
      {error && <div className="error">{error}</div>}
      {ticket && (
        <div className="card flat row between">
          <span>
            At least <strong>{ticket.min_cpu}</strong> and <strong>{ticket.min_gpu}</strong>, {ticket.min_ram_gb}GB RAM,{" "}
            {storage(ticket.min_storage_gb)} storage, up to {money(ticket.max_cents, { whole: true })}
          </span>
          <span className="row">
            <StatusTag status={ticket.status} />
            {ticket.status === "open" && <button className="btn ghost small" onClick={close}>Close ticket</button>}
          </span>
        </div>
      )}
      <h2 style={{ marginTop: 24 }}>Matches</h2>
      {!matches && !error && <p className="mute">Loading…</p>}
      {matches && (matches.length ? (
        <div className="grid">{matches.map((l) => <ListingCard key={l.id} l={l} />)}</div>
      ) : <p className="mute">No matching PC is listed right now. We will notify you when one is.</p>)}
    </div>
  );
}

export default function TicketPage() {
  return <Suspense fallback={<PageLoading />}><Inner /></Suspense>;
}
