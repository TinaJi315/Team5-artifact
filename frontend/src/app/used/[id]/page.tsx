"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import AddressForm from "@/components/AddressForm";
import { PageLoading } from "@/components/Loading";
import PhotoGallery from "@/components/PhotoGallery";
import TestSheetView from "@/components/TestSheetView";
import { api, money, storage, type ShipTo, type UsedListing } from "@/lib/api";
import { useMe } from "@/lib/me";

function Inner() {
  const { id } = useParams<{ id: string }>();
  const { user } = useMe();
  const router = useRouter();
  const [l, setL] = useState<UsedListing | null>(null);
  const [error, setError] = useState("");
  const [ordering, setOrdering] = useState(false);

  useEffect(() => {
    api.get<UsedListing>(`/api/used/listings/${id}`).then(setL).catch((e: Error) => setError(e.message));
  }, [id]);

  if (error) return <div className="page narrow"><div className="error">{error}</div><Link href="/used">Back to second-hand PCs</Link></div>;
  if (!l) return <PageLoading />;

  const order = async (ship: ShipTo) => {
    const r = await api.post<{ id: number }>(`/api/used/listings/${l.id}/order`, ship);
    router.push(`/account/used-orders/${r.id}`);
  };

  return (
    <div className="page">
      <p className="small"><Link href="/used">← Second-hand PCs</Link></p>
      <div className="grid detail-grid" style={{ gridTemplateColumns: "repeat(auto-fit, minmax(300px, 1fr))", gap: 28 }}>
        <PhotoGallery photos={l.photos} />
        <div>
          <h1>{l.gpu}</h1>
          <p className="mute">{l.cpu} · {l.ram_gb}GB RAM · {storage(l.storage_gb)} storage</p>
          <div className="row"><span className="price">{money(l.price_cents)}</span><span className="tag">Grade {l.grade}</span>{l.status === "reserved" && <span className="tag accent">Reserved</span>}</div>
          {l.condition_notes && <p style={{ marginTop: 12 }}>{l.condition_notes}</p>}

          <div className="notice" style={{ margin: "16px 0" }}>
            <strong>{l.guarantee_days}-day guarantee.</strong> Specs and results below are from our own testing. Returns are only
            accepted if the PC is not as described.
          </div>

          {l.status === "reserved" ? (
            <p className="mute">Someone has ordered this PC. If the order is cancelled it will be available again.</p>
          ) : ordering ? (
            user ? (
              <AddressForm onSubmit={order} onCancel={() => setOrdering(false)} />
            ) : <p><Link href={`/login?next=/used/${l.id}`}>Log in</Link> to order.</p>
          ) : (
            <button className="btn big" onClick={() => setOrdering(true)}>Order this PC</button>
          )}
        </div>
      </div>

      <div className="card flat" style={{ marginTop: 28 }}>
        <h2>Test results</h2>
        <TestSheetView tests={l.tests} />
      </div>
    </div>
  );
}

export default function ListingPage() {
  return <Suspense fallback={<PageLoading />}><Inner /></Suspense>;
}
