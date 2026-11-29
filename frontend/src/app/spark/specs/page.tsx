"use client";

import { useEffect, useState } from "react";
import SparkNav from "@/components/spark/SparkNav";
import { api, type Product } from "@/lib/api";
import { SPECS } from "@/lib/spark-specs";
import s from "../spark.module.css";

// Tech specs for the Spark, laid out like a spec sheet: a heading on the left, the details on the right.

const SLUG = "spark";

export default function SparkSpecsPage() {
  const [p, setP] = useState<Product | null>(null);
  useEffect(() => {
    api.get<Product>(`/api/products/${SLUG}`).then(setP).catch(() => {});
  }, []);
  const name = p?.name ?? "Spark";

  return (
    <div className={s.page}>
      <SparkNav name={name} slug={SLUG} page="specs" />
      <main className={s.specs}>
        <h1 className={s.specsTitle}>{name}</h1>

        {SPECS.map((g) => (
          <section key={g.title} className={s.specRow}>
            <h2>{g.title}</h2>
            <div className={s.specBody}>
              {g.items.map((it) => (
                <div key={it.name}>
                  <b>{it.name}</b>
                  {it.lines.length > 0 && <ul>{it.lines.map((l) => <li key={l}>{l}</li>)}</ul>}
                </div>
              ))}
              {g.note && <p className={s.specNote}>{g.note}</p>}
            </div>
          </section>
        ))}
      </main>
    </div>
  );
}
