"use client";

import { useEffect, useState } from "react";
import { api, type SavedAddress, type ShipTo } from "@/lib/api";
import { cityLine, streetLine } from "./ShipAddress";
import s from "./address.module.css";

// Checkout address step, shared by the used and new-PC order pages, backed by the account's address book.
// No saved address: the add form. Saved ones: cards to pick from, "+ Add new address", and edit/remove on each.
// The order gets a copy of the chosen address. onSubmit may throw; its message is shown.

const EMPTY: ShipTo = { ship_name: "", ship_line1: "", ship_line2: "", ship_city: "", ship_province: "", ship_postal_code: "", ship_phone: "" };
const shipOf = (a: SavedAddress): ShipTo => ({
  ship_name: a.ship_name, ship_line1: a.ship_line1, ship_line2: a.ship_line2, ship_city: a.ship_city,
  ship_province: a.ship_province, ship_postal_code: a.ship_postal_code, ship_phone: a.ship_phone,
});

function EditAddress({ start, title, onSave, onCancel }: {
  start: ShipTo; title: string; onSave: (a: ShipTo) => Promise<void>; onCancel?: () => void;
}) {
  const [a, setA] = useState<ShipTo>(start);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await onSave(a);
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  };
  const field = (k: keyof ShipTo, label: string, opt = false) => (
    <label className="field"><span>{label}{opt ? " (optional)" : ""}</span>
      <input value={a[k]} onChange={(e) => setA({ ...a, [k]: e.target.value })} required={!opt} />
    </label>
  );
  return (
    <form onSubmit={submit}>
      <h3>{title}</h3>
      {error && <div className="error">{error}</div>}
      {field("ship_name", "Full name")}
      {field("ship_line1", "Address")}
      {field("ship_line2", "Apartment, suite", true)}
      {field("ship_city", "City")}
      {field("ship_province", "Province")}
      {field("ship_postal_code", "Postal code")}
      {field("ship_phone", "Phone")}
      <div className="row">
        <button className="btn" disabled={busy}>{busy ? "Saving…" : "Save address"}</button>
        {onCancel && <button type="button" className="btn ghost" onClick={onCancel}>Cancel</button>}
      </div>
    </form>
  );
}

export default function AddressForm({ onSubmit, onCancel }: { onSubmit: (ship: ShipTo) => Promise<void>; onCancel: () => void }) {
  const [list, setList] = useState<SavedAddress[] | null>(null);
  const [chosen, setChosen] = useState<number | null>(null);
  const [editing, setEditing] = useState<number | "new" | null>(null);
  const [removing, setRemoving] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    api.get<{ addresses: SavedAddress[] }>("/api/addresses")
      .then((r) => {
        setList(r.addresses);
        if (r.addresses.length === 1) setChosen(r.addresses[0].id);
      })
      .catch((e: Error) => { setList([]); setError(e.message); });
  }, []);

  if (!list) return <p className="mute">Loading your addresses…</p>;

  const add = async (a: ShipTo) => {
    const made = await api.post<SavedAddress>("/api/addresses", a);
    setList([...list, made]);
    setChosen(made.id);
    setEditing(null);
  };
  const update = (id: number) => async (a: ShipTo) => {
    const saved = await api.put<SavedAddress>(`/api/addresses/${id}`, a);
    setList(list.map((x) => (x.id === id ? saved : x)));
    setEditing(null);
  };
  const remove = async (id: number) => {
    setError("");
    try {
      await api.del(`/api/addresses/${id}`);
      setList(list.filter((x) => x.id !== id));
      if (chosen === id) setChosen(null);
    } catch (err) {
      setError((err as Error).message);
    }
    setRemoving(null);
  };
  const place = async () => {
    const a = list.find((x) => x.id === chosen);
    if (!a || busy) return;
    setBusy(true);
    setError("");
    try {
      await onSubmit(shipOf(a));
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  };

  // nothing saved yet, or adding one: the form
  if (list.length === 0 || editing === "new")
    return (
      <div className="card flat">
        <EditAddress start={EMPTY} title={list.length === 0 ? "Add a shipping address" : "New address"}
          onSave={add} onCancel={list.length === 0 ? onCancel : () => setEditing(null)} />
      </div>
    );

  const editingOne = list.find((x) => x.id === editing);
  if (editingOne)
    return (
      <div className="card flat">
        <EditAddress start={shipOf(editingOne)} title="Edit address" onSave={update(editingOne.id)} onCancel={() => setEditing(null)} />
      </div>
    );

  return (
    <div className="card flat">
      <h3>Ship to</h3>
      {error && <div className="error">{error}</div>}
      <div className={s.list}>
        {list.map((a) => (
          <div key={a.id}>
            <button type="button" className={`choice ${s.card}`} aria-pressed={chosen === a.id}
              onClick={() => setChosen(chosen === a.id ? null : a.id)}>
              <b>{a.ship_name}</b>
              <span>{streetLine(a)}</span>
              <span>{cityLine(a)}</span>
              {a.ship_phone && <span>{a.ship_phone}</span>}
            </button>
            <div className={s.tools}>
              <button type="button" onClick={() => setEditing(a.id)}>Edit</button>
              {removing === a.id ? (
                <>
                  <button type="button" className={s.danger} onClick={() => remove(a.id)}>Yes, remove</button>
                  <button type="button" onClick={() => setRemoving(null)}>Keep</button>
                </>
              ) : (
                <button type="button" onClick={() => setRemoving(a.id)}>Remove</button>
              )}
            </div>
          </div>
        ))}
        <button type="button" className={s.add} onClick={() => setEditing("new")}>+ Add new address</button>
      </div>
      <div className="row">
        <button className="btn" onClick={place} disabled={chosen === null || busy}>{busy ? "Placing…" : "Place order"}</button>
        <button type="button" className="btn ghost" onClick={onCancel}>Cancel</button>
      </div>
      {chosen === null && <p className="mute small" style={{ marginTop: 10 }}>Pick an address to ship to.</p>}
    </div>
  );
}
