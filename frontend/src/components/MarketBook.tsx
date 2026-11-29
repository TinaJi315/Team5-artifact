"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { api, money, type Market, type MarketSide } from "@/lib/api";
import s from "./market.module.css";

// The second-hand market on the home page, shown like a trading order book:
// buyers' budgets on the left (highest first), PCs for sale on the right (lowest first).

function Side({ title, side, headline, colLabel, unit, restWord, href, button, note, tone }: {
  title: string;
  side: MarketSide;
  headline: React.ReactNode;
  colLabel: string;
  unit: string;
  restWord: string;
  href: string;
  button: string;
  note: string;
  tone: "buy" | "sell";
}) {
  return (
    <div className={s.side}>
      <h3>{title}</h3>
      <div className={s.headline}>{headline}</div>
      <table className={s.table}>
        <thead><tr><th>{colLabel}</th><th>{unit}</th></tr></thead>
        <tbody>
          {side.levels.map((l) => (
            <tr key={l.cents}><td>{money(l.cents, { whole: true })}</td><td>{l.count}</td></tr>
          ))}
          {side.rest && (
            <tr><td>{money(side.rest.cents, { whole: true })} {restWord}</td><td>{side.rest.count}</td></tr>
          )}
          {side.levels.length === 0 && <tr><td colSpan={2} className={s.empty}>None yet</td></tr>}
        </tbody>
      </table>
      <Link href={href} className={`${s.button} ${tone === "buy" ? s.buy : s.sell}`}>{button}</Link>
      <p className={s.note}>{note}</p>
    </div>
  );
}

export default function MarketBook() {
  const [m, setM] = useState<Market | null>(null);
  const [error, setError] = useState(false);
  useEffect(() => {
    api.get<Market>("/api/used/market").then(setM).catch(() => setError(true));
  }, []);

  const b = m?.buyers;
  const sl = m?.sellers;
  return (
    <section className={s.market} id="market">
      <h2>Second-hand market</h2>
      <p className={s.lead}>Every PC is sent to us and tested before it&apos;s listed.</p>
      {error && <p className={s.lead}>The market couldn&apos;t load. Try again in a moment.</p>}
      {b && sl && (
        <div className={s.book}>
          <Side
            title="Buyers"
            side={b}
            headline={b.total ? <><b>{b.total}</b> {b.total === 1 ? "person wants" : "people want"} to buy at <b>{money(b.levels[0].cents, { whole: true })}</b> or lower</> : "No buy requests yet"}
            colLabel="Budget"
            unit="Buyers"
            restWord="or lower"
            href="/used/buy"
            button="I want to buy"
            note="Post your budget and minimum specs. We tell you when a match is listed."
            tone="buy"
          />
          <Side
            title="For sale"
            side={sl}
            headline={sl.total ? <><b>{sl.total}</b> tested {sl.total === 1 ? "PC" : "PCs"} for sale starting at <b>{money(sl.levels[0].cents, { whole: true })}</b></> : "No PCs listed yet"}
            colLabel="Price"
            unit="PCs"
            restWord="or higher"
            href="/used/guide"
            button="I want to sell"
            note="Send us your PC. We test it, price it, and sell it for you."
            tone="sell"
          />
        </div>
      )}
      <p className={s.browse}><Link href="/used">Browse every PC for sale ›</Link></p>
    </section>
  );
}
