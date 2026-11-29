"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import ListingCard from "@/components/ListingCard";
import TicketForm from "@/components/TicketForm";
import { api, dollarsToCents, type HwModel, type UsedListing } from "@/lib/api";
import { usePickList } from "@/lib/pick-list";

export default function UsedPage() {
  const [list, setList] = useState<UsedListing[] | null>(null);
  const [error, setError] = useState("");
  const [f, setF] = useState({ gpu: "", cpu: "", ram: "", max: "" });
  // Loaded once here and shared with the ticket form below.
  const { items: cpus } = usePickList<HwModel>("/api/hw-models?kind=cpu", "models");
  const { items: gpus } = usePickList<HwModel>("/api/hw-models?kind=gpu", "models");

  // Filters are model picks (turned into the model's score) plus RAM and a dollar cap. The effect keys on the
  // query string, so the model lists arriving (or a keystroke that doesn't change the query) doesn't refetch.
  const q = new URLSearchParams();
  const gpu = gpus.find((m) => String(m.id) === f.gpu);
  const cpu = cpus.find((m) => String(m.id) === f.cpu);
  if (gpu?.score != null) q.set("min_gpu_score", String(gpu.score));
  if (cpu?.score != null) q.set("min_cpu_score", String(cpu.score));
  if (f.ram) q.set("min_ram_gb", f.ram);
  const max = dollarsToCents(f.max);
  if (!Number.isNaN(max)) q.set("max_cents", String(max));
  const query = q.toString();

  useEffect(() => {
    let live = true;
    api.get<{ listings: UsedListing[] }>(`/api/used/listings?${query}`)
      .then((r) => { if (live) { setList(r.listings); setError(""); } })
      .catch((e: Error) => { if (live) setError(e.message); });
    return () => { live = false; };
  }, [query]);

  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => setF({ ...f, [k]: e.target.value });

  return (
    <div className="page">
      <div className="row between">
        <h1>Second-hand PCs</h1>
        <Link className="btn secondary" href="/used/guide">Sell yours</Link>
      </div>
      <p className="mute">Every PC is tested by us. The specs and test results shown are ours, not the seller&apos;s.</p>

      <div className="card flat" style={{ margin: "16px 0 24px" }}>
        <div className="grid" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(190px, 1fr))" }}>
          <label className="field"><span>At least this GPU</span>
            <select value={f.gpu} onChange={set("gpu")}><option value="">Any</option>{gpus.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}</select>
          </label>
          <label className="field"><span>At least this CPU</span>
            <select value={f.cpu} onChange={set("cpu")}><option value="">Any</option>{cpus.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}</select>
          </label>
          <label className="field"><span>RAM</span>
            <select value={f.ram} onChange={set("ram")}><option value="">Any</option>{[8, 16, 32, 64].map((n) => <option key={n} value={n}>{n}GB or more</option>)}</select>
          </label>
          <label className="field"><span>Max price (CAD $)</span>
            <input inputMode="decimal" value={f.max} onChange={set("max")} placeholder="Any" />
          </label>
        </div>
      </div>

      {error && <div className="error">{error}</div>}
      {!list && !error && <p className="mute">Loading…</p>}
      {list && (list.length ? (
        <div className="grid">{list.map((l) => <ListingCard key={l.id} l={l} />)}</div>
      ) : <p className="mute">No PCs match right now. Post a buy ticket below and we will tell you when one is listed.</p>)}

      <TicketForm next="/used" models={{ cpus, gpus }} />
    </div>
  );
}
