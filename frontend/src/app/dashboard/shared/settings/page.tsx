"use client";

import { useState } from "react";
import { AdminOnly, Loading, useStaffData } from "@/components/Dash";
import { api, type PublicSettings } from "@/lib/api";
import { useMe } from "@/lib/me";

const FIELDS: { key: keyof PublicSettings; label: string; hint: string; numeric?: boolean }[] = [
  { key: "store_name", label: "Store name", hint: "Shown in the header and page titles (1 to 60 characters)." },
  { key: "fee_percent", label: "Consignment fee (%)", hint: "0 to 50. Fixed on each PC when it is listed; PCs already listed keep theirs.", numeric: true },
  { key: "used_guarantee_days", label: "Second-hand guarantee (days)", hint: "1 to 365. Returns window and payout hold.", numeric: true },
];

function Settings() {
  const { refresh } = useMe();
  // all admin-settable keys are public, so the public read is the source here
  const { data, error, busy, run } = useStaffData<PublicSettings>("/api/settings/public");
  if (!data) return <Loading error={error} />;
  return (
    <div className="stack">
      <h1>Settings</h1>
      {error && <div className="error">{error}</div>}
      {FIELDS.map((f) => (
        <SettingRow key={`${f.key}-${data[f.key]}`} field={f} value={String(data[f.key])} busy={busy}
          onSave={async (value) => {
            if (await run(() => api.post("/api/admin/settings", { key: f.key, value })) && f.key === "store_name") await refresh();
          }} />
      ))}
    </div>
  );
}

function SettingRow({ field, value, busy, onSave }: {
  field: (typeof FIELDS)[number]; value: string; busy: boolean; onSave: (v: string) => void;
}) {
  const [v, setV] = useState(value);
  return (
    <form className="card flat" onSubmit={(e) => { e.preventDefault(); onSave(v.trim()); }}>
      <label className="field" style={{ marginBottom: 6 }}><span>{field.label}</span>
        <div className="inline-form">
          <input value={v} onChange={(e) => setV(e.target.value)} inputMode={field.numeric ? "numeric" : undefined} required style={{ flex: 1 }} />
          <button className="btn small" disabled={busy || v.trim() === value}>Save</button>
        </div>
      </label>
      <div className="mute small">{field.hint}</div>
    </form>
  );
}

export default function SettingsPage() {
  return <AdminOnly title="Settings"><Settings /></AdminOnly>;
}
