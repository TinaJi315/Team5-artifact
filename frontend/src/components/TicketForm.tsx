"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { api, dollarsToCents, storage, type HwModel } from "@/lib/api";
import { useMe } from "@/lib/me";
import { usePickList } from "@/lib/pick-list";

/**
 * The buy-ticket form: minimum specs and a budget. Used on /used and /used/buy.
 * models: the CPU and GPU lists when the page already has them; otherwise the form loads its own.
 */
export default function TicketForm({ next, title = "Not here yet? Post a buy ticket", models }: {
  next: string;
  title?: string;
  models?: { cpus: HwModel[]; gpus: HwModel[] };
}) {
  const { user } = useMe();
  const router = useRouter();
  const ownCpus = usePickList<HwModel>(models ? null : "/api/hw-models?kind=cpu", "models").items;
  const ownGpus = usePickList<HwModel>(models ? null : "/api/hw-models?kind=gpu", "models").items;
  const cpus = models?.cpus ?? ownCpus;
  const gpus = models?.gpus ?? ownGpus;
  const [f, setF] = useState({ cpu: "", gpu: "", ram: "16", storage: "500", max: "" });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    const max = dollarsToCents(f.max);
    if (!f.cpu || !f.gpu) return setError("Pick a CPU and a GPU.");
    if (Number.isNaN(max)) return setError("Enter your maximum price in dollars.");
    setBusy(true);
    try {
      const r = await api.post<{ id: number }>("/api/used/tickets", {
        min_cpu_id: Number(f.cpu),
        min_gpu_id: Number(f.gpu),
        min_ram_gb: Number(f.ram),
        min_storage_gb: Number(f.storage),
        max_cents: max,
      });
      router.push(`/used/tickets/${r.id}`);
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  };

  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => setF({ ...f, [k]: e.target.value });

  return (
    <div className="card" style={{ marginTop: 32 }}>
      <h2>{title}</h2>
      <p className="mute">Tell us the minimum you want and your budget. When a matching PC is listed, you get a notification.</p>
      {!user ? (
        <p><Link href={`/login?next=${encodeURIComponent(next)}`}>Log in</Link> to post a ticket.</p>
      ) : (
        <form onSubmit={submit}>
          {error && <div className="error">{error}</div>}
          <div className="grid" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(200px, 1fr))" }}>
            <label className="field"><span>Minimum CPU</span>
              <select value={f.cpu} onChange={set("cpu")}>
                <option value="">Choose…</option>
                {cpus.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
              </select>
            </label>
            <label className="field"><span>Minimum GPU</span>
              <select value={f.gpu} onChange={set("gpu")}>
                <option value="">Choose…</option>
                {gpus.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
              </select>
            </label>
            <label className="field"><span>Minimum RAM (GB)</span>
              <select value={f.ram} onChange={set("ram")}>
                {[8, 16, 32, 64, 128].map((n) => <option key={n} value={n}>{n}GB</option>)}
              </select>
            </label>
            <label className="field"><span>Minimum storage (GB)</span>
              <select value={f.storage} onChange={set("storage")}>
                {[250, 500, 1000, 2000, 4000].map((n) => <option key={n} value={n}>{storage(n)}</option>)}
              </select>
            </label>
            <label className="field"><span>Maximum price (CAD $)</span>
              <input inputMode="decimal" value={f.max} onChange={set("max")} placeholder="1200" />
            </label>
          </div>
          <button className="btn" disabled={busy}>{busy ? "Posting…" : "Post ticket"}</button>
        </form>
      )}
    </div>
  );
}
