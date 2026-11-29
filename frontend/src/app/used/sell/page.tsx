"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { api, ApiError, type PublicSettings } from "@/lib/api";
import { useMe } from "@/lib/me";

const STEPS = [
  ["Apply", "Describe your PC and add a few photos."],
  ["Send it in", "If we accept, you drop it off or ship it to us."],
  ["We test it", "We test every part, grade it and propose a price."],
  ["We sell it", "You accept the price (or counter once). When it sells and the guarantee window passes, you are paid."],
];

export default function SellPage() {
  const { user, loading } = useMe();
  const router = useRouter();
  const [fee, setFee] = useState<number | null>(null);
  const [f, setF] = useState({ description: "", city: "", handoff: "dropoff", phone: "" });
  const [files, setFiles] = useState<File[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api.get<PublicSettings>("/api/settings/public").then((s) => setFee(s.fee_percent)).catch(() => {});
  }, []);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setBusy(true);
    let id: number;
    try {
      id = (await api.post<{ id: number }>("/api/consignments", f)).id;
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
      return;
    }
    // The application exists now; a failed photo shouldn't lose it, so go on to the page and say so.
    let failed = 0;
    for (const file of files) {
      try {
        await api.upload(`/api/consignments/${id}/photos`, file);
      } catch (err) {
        failed++;
        if (!(err instanceof ApiError)) break;
      }
    }
    router.push(`/account/consignments/${id}${failed ? "?photos=failed" : ""}`);
  };

  return (
    <div className="page narrow">
      <h1>Sell your PC</h1>
      <p className="mute">
        We test it, price it with you and sell it for you.{fee != null && <> Our fee is {fee}% of the sale price.</>}
      </p>
      <ol className="stack" style={{ paddingLeft: 20 }}>
        {STEPS.map(([t, d]) => <li key={t}><strong>{t}.</strong> {d}</li>)}
      </ol>

      {loading ? null : !user ? (
        <p><Link href="/login?next=/used/sell">Log in</Link> to apply.</p>
      ) : (
        <form onSubmit={submit} className="card" style={{ marginTop: 24 }}>
          <h2>Application</h2>
          {error && <div className="error">{error}</div>}
          <label className="field"><span>Describe the PC (parts, age, any faults)</span>
            <textarea required value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} />
          </label>
          <label className="field"><span>City</span>
            <input required value={f.city} onChange={(e) => setF({ ...f, city: e.target.value })} />
          </label>
          <label className="field"><span>How will you get it to us?</span>
            <select value={f.handoff} onChange={(e) => setF({ ...f, handoff: e.target.value })}>
              <option value="dropoff">I will drop it off</option>
              <option value="ship">I will ship it</option>
            </select>
          </label>
          <label className="field"><span>Contact phone</span>
            <input required value={f.phone} onChange={(e) => setF({ ...f, phone: e.target.value })} />
          </label>
          <label className="field"><span>Photos (optional, up to a few)</span>
            <input type="file" accept="image/*" multiple onChange={(e) => setFiles(Array.from(e.target.files ?? []))} />
          </label>
          <button className="btn" disabled={busy}>{busy ? "Sending…" : "Send application"}</button>
        </form>
      )}
    </div>
  );
}
