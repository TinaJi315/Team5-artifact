"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import MarketBook from "@/components/MarketBook";
import ExplodedBuild from "@/components/scroll/ExplodedBuild";
import { api, money, type Product } from "@/lib/api";
import { HERO_DIR, HERO_PARTS } from "@/lib/showcase";
import s from "./home.module.css";

// Home: the new PC taking itself apart as you scroll (Buy appears at the end), then the second-hand market.
// The hero video is the Spark's build; the first active product supplies its name, line and price.

export default function Home() {
  const [p, setP] = useState<Product | null>(null);
  useEffect(() => {
    api.get<{ products: Product[] }>("/api/products")
      .then((r) => setP(r.products.find((x) => x.active) ?? null))
      .catch(() => {});
  }, []);

  return (
    <div className={s.home}>
      <ExplodedBuild
        dir={HERO_DIR}
        parts={HERO_PARTS}
        title={p?.name ?? " "}
        sub={p?.tagline ?? " "}
        end={
          <>
            <p className={s.click}>Click any part to see what it is.</p>
            <div className={s.ctas}>
              <Link href={p ? `/new/${p.slug}` : "/new"} className={s.buy}>Buy</Link>
              <Link href="/spark" className={s.more}>Learn more ›</Link>
            </div>
            {p && <p className={s.from}>From {money(p.price_cents, { whole: true })}</p>}
          </>
        }
      />
      <MarketBook />
    </div>
  );
}
