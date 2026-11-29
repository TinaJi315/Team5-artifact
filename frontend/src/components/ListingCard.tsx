import Link from "next/link";
import { money, storage, type UsedListing } from "@/lib/api";

export default function ListingCard({ l }: { l: UsedListing }) {
  return (
    <Link href={`/used/${l.id}`} className="card flat" style={{ color: "var(--ink)" }}>
      {/* eslint-disable-next-line @next/next/no-img-element -- uploaded files served by the API */}
      {l.photos[0] ? <img className="thumb" src={l.photos[0]} alt="" /> : <div className="thumb" />}
      <div className="row between" style={{ marginTop: 10 }}>
        <strong>{l.gpu}</strong>
        <span className="tag">Grade {l.grade}</span>
      </div>
      <div className="mute small">{l.cpu} · {l.ram_gb}GB RAM · {storage(l.storage_gb)}</div>
      <div className="price" style={{ marginTop: 6 }}>{money(l.price_cents)}</div>
    </Link>
  );
}
