"use client";

import { useState } from "react";
import { Loading, Tabs, useStaffData, type Run } from "@/components/Dash";
import { api, type HwModel } from "@/lib/api";

export default function Hardware() {
  const [kind, setKind] = useState<"cpu" | "gpu">("gpu");
  const { data, error, busy, run } = useStaffData<{ models: HwModel[] }>(`/api/admin/hw-models?kind=${kind}`);
  const [name, setName] = useState("");
  const [score, setScore] = useState("");

  const add = async (e: React.FormEvent) => {
    e.preventDefault();
    if (await run(() => api.post("/api/admin/hw-models", { kind, name, score: Number(score) }))) {
      setName("");
      setScore("");
    }
  };

  return (
    <div className="stack">
      <h1>Hardware list</h1>
      <p className="mute">
        The CPU tier list and GPU scores behind buy-ticket matching, the test sheet pick-lists and price references. Models without a
        score are not offered to customers.
      </p>
      <Tabs tabs={[["gpu", "GPUs"], ["cpu", "CPUs"]]} value={kind} onChange={(v) => setKind(v as "cpu" | "gpu")} />
      {error && data && <div className="error">{error}</div>}
      <form className="inline-form" onSubmit={add}>
        <input placeholder={kind === "gpu" ? "e.g. RTX 4060" : "e.g. Ryzen 5 5600"} value={name} onChange={(e) => setName(e.target.value)} required style={{ flex: 1 }} />
        <input placeholder="Score" type="number" min={1} max={100000} value={score} onChange={(e) => setScore(e.target.value)} required style={{ width: 110 }} />
        <button className="btn small" disabled={busy}>Add or update {kind.toUpperCase()}</button>
      </form>
      {!data ? <Loading error={error} /> : (
        <div className="table-wrap">
          <table>
            <thead><tr><th>Model</th><th className="num">Score</th><th>Source</th><th></th></tr></thead>
            <tbody>
              {data.models.map((m) => <ModelRow key={`${m.id}-${m.score}`} m={m} busy={busy} run={run} />)}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function ModelRow({ m, busy, run }: { m: HwModel; busy: boolean; run: Run }) {
  const [score, setScore] = useState(m.score == null ? "" : String(m.score));
  const changed = score !== (m.score == null ? "" : String(m.score));
  return (
    <tr className={m.score == null ? "flag" : undefined}>
      <td>{m.name}</td>
      <td className="num">
        <input type="number" min={1} max={100000} value={score} placeholder="no score" onChange={(e) => setScore(e.target.value)}
          style={{ width: 110, padding: "4px 8px", textAlign: "right" }} aria-label={`Score for ${m.name}`} />
      </td>
      <td className="mute small">{m.source}</td>
      <td>
        {changed && score && (
          <button className="btn small" disabled={busy} onClick={() => run(() => api.post("/api/admin/hw-models", { id: m.id, score: Number(score) }))}>
            Save
          </button>
        )}
      </td>
    </tr>
  );
}
