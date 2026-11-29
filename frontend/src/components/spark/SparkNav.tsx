"use client";

import Link from "next/link";
import s from "@/app/spark/spark.module.css";

// The Spark's own bar under the site menu: Overview (/spark), Tech Specs (/spark/specs) and Buy.

export default function SparkNav({ name, slug, page }: { name: string; slug: string; page: "overview" | "specs" }) {
  return (
    <nav className={s.local}>
      <b>{name}</b>
      <div className={s.localLinks}>
        <Link href="/spark" aria-current={page === "overview" ? "page" : undefined}>Overview</Link>
        <Link href="/spark/specs" aria-current={page === "specs" ? "page" : undefined}>Tech Specs</Link>
      </div>
      <Link href={`/new/${slug}`} className={s.buySmall}>Buy</Link>
    </nav>
  );
}
