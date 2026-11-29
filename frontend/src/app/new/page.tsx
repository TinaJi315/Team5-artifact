"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { api, availabilityText, money, type Product } from "@/lib/api";

export default function NewPage() {
  const [list, setList] = useState<Product[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    api.get<{ products: Product[] }>("/api/products").then((r) => setList(r.products)).catch((e: Error) => setError(e.message));
  }, []);

  return (
    <div className="page">
      <h1>New PCs</h1>
      <p className="mute">Built and tested by us, with a manufacturer-parts warranty.</p>
      {error && <div className="error">{error}</div>}
      {!list && !error && <p className="mute">Loading…</p>}
      {list && (list.length ? (
        <div className="grid">
          {list.map((p) => (
            <Link key={p.id} href={`/new/${p.slug}`} className="card flat" style={{ color: "var(--ink)" }}>
              {/* eslint-disable-next-line @next/next/no-img-element -- uploaded files served by the API */}
              {p.photos?.[0] ? <img className="thumb" src={p.photos[0]} alt="" /> : <div className="thumb" />}
              <h3 style={{ marginTop: 10 }}>{p.name}</h3>
              <div className="mute small">{p.tagline}</div>
              <div className="price" style={{ marginTop: 6 }}>{money(p.price_cents)}</div>
              <div className="small">{availabilityText(p)}</div>
            </Link>
          ))}
        </div>
      ) : <p className="mute">No PCs are available right now.</p>)}
    </div>
  );
}
