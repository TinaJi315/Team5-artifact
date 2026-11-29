"use client";

import Link from "next/link";
import { useState } from "react";
import { Loading, useStaffData } from "@/components/Dash";
import { api, availabilityText, centsToDollars, dollarsToCents, money, type AdminProduct, type Part } from "@/lib/api";
import { PickError, usePickList } from "@/lib/pick-list";
import { partCategoryLabel } from "@/lib/staff";

export default function Products() {
  const { data, error, busy, run } = useStaffData<{ products: AdminProduct[] }>("/api/admin/products");
  const { items: parts, error: partsError } = usePickList<Part>("/api/admin/parts", "parts");
  const [editing, setEditing] = useState<AdminProduct | "new" | null>(null);

  const save = async (body: unknown) => {
    if (await run(() => api.post("/api/admin/products", body))) setEditing(null);
  };

  return (
    <div className="stack">
      <div className="row between">
        <h1 style={{ margin: 0 }}>Products</h1>
        {!editing && <button className="btn small" onClick={() => setEditing("new")}>Add a product</button>}
      </div>
      <p className="mute">New PCs and their parts lists (BOMs). Ordering reserves the BOM&rsquo;s parts from stock.</p>
      {data && error && <div className="error">{error}</div>}
      {editing && (
        <ProductForm key={editing === "new" ? "new" : editing.id} p={editing === "new" ? null : editing} parts={parts} partsError={partsError}
          busy={busy} onSave={save} onCancel={() => setEditing(null)} />
      )}
      {!data ? <Loading error={error} /> : data.products.map((p) => (
        <div key={p.id} className="card flat stack">
          <div className="row between">
            <span>
              <b>{p.name}</b> <span className="mute small">/{p.slug}</span>{" "}
              {p.active ? <span className="tag ok">Active</span> : <span className="tag">Hidden</span>}{" "}
              <span className={`tag ${p.availability === "in_stock" ? "ok" : "warn"}`}>{availabilityText(p)}</span>
            </span>
            <span className="row">
              <span className="price" style={{ fontSize: 18 }}>{money(p.price_cents)}</span>
              {p.active && <Link href={`/new/${p.slug}`} className="small">View</Link>}
              <button className="btn small ghost" onClick={() => setEditing(p)}>Edit</button>
            </span>
          </div>
          <div className="mute small">{p.tagline} · {p.warranty_months}-month warranty · builds in {p.build_days} days</div>
          <div className="table-wrap">
            <table>
              <tbody>
                {p.parts.map((x) => (
                  <tr key={x.part_id}><td style={{ width: 130 }} className="mute">{partCategoryLabel(x.category)}</td><td>{x.name}</td><td className="num">× {x.qty}</td></tr>
                ))}
                {p.parts.length === 0 && <tr><td className="mute">No parts list yet.</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
      ))}
    </div>
  );
}

type BomLine = { part_id: string; qty: string };

function ProductForm({ p, parts, partsError, busy, onSave, onCancel }: {
  p: AdminProduct | null; parts: Part[]; partsError: string; busy: boolean; onSave: (body: unknown) => void; onCancel: () => void;
}) {
  const [f, setF] = useState({
    slug: p?.slug ?? "",
    name: p?.name ?? "",
    tagline: p?.tagline ?? "",
    price: p ? centsToDollars(p.price_cents) : "",
    warranty_months: String(p?.warranty_months ?? 24),
    build_days: String(p?.build_days ?? 7),
    active: p?.active ?? false,
    photos: (p?.photos ?? []).join("\n"),
  });
  const [bom, setBom] = useState<BomLine[]>(p?.parts.map((x) => ({ part_id: String(x.part_id), qty: String(x.qty) })) ?? []);
  const [error, setError] = useState("");

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const price_cents = dollarsToCents(f.price);
    if (Number.isNaN(price_cents)) return setError("Enter the price in dollars.");
    const lines = bom.filter((l) => l.part_id).map((l) => ({ part_id: Number(l.part_id), qty: Number(l.qty) }));
    if (lines.some((l) => !(l.qty > 0))) return setError("Each part needs a quantity of at least 1.");
    setError("");
    onSave({
      ...(p ? { id: p.id } : {}),
      slug: f.slug,
      name: f.name,
      tagline: f.tagline,
      price_cents,
      warranty_months: Number(f.warranty_months),
      build_days: Number(f.build_days),
      active: f.active,
      photos: f.photos.split("\n").map((s) => s.trim()).filter(Boolean),
      parts: lines,
    });
  };
  const text = (k: "slug" | "name" | "tagline" | "price" | "warranty_months" | "build_days") => (e: React.ChangeEvent<HTMLInputElement>) =>
    setF({ ...f, [k]: e.target.value });

  return (
    <form className="card flat stack" onSubmit={submit}>
      <h3>{p ? `Edit ${p.name}` : "Add a product"}</h3>
      {error && <div className="error">{error}</div>}
      <div className="form-grid">
        <label className="field"><span>Name</span><input value={f.name} onChange={text("name")} required /></label>
        <label className="field"><span>Slug (lowercase, dashes)</span><input value={f.slug} onChange={text("slug")} required pattern="[a-z0-9-]+" /></label>
        <label className="field"><span>Price ($)</span><input inputMode="decimal" value={f.price} onChange={text("price")} required /></label>
        <label className="field"><span>Warranty (months)</span><input type="number" min={1} value={f.warranty_months} onChange={text("warranty_months")} required /></label>
        <label className="field"><span>Build days (when parts are short)</span><input type="number" min={1} value={f.build_days} onChange={text("build_days")} required /></label>
      </div>
      <label className="field"><span>Tagline</span><input value={f.tagline} onChange={text("tagline")} /></label>
      <label className="field"><span>Photo paths, one per line</span>
        <textarea value={f.photos} onChange={(e) => setF({ ...f, photos: e.target.value })} style={{ minHeight: 60 }} />
      </label>
      <label className="row small" style={{ gap: 8 }}>
        <input type="checkbox" checked={f.active} onChange={(e) => setF({ ...f, active: e.target.checked })} style={{ width: "auto" }} />
        Active (shown in the shop)
      </label>
      <div>
        <b className="small">Parts list</b>
        <PickError error={partsError} />
        {bom.map((l, i) => (
          <div key={i} className="inline-form" style={{ marginTop: 6 }}>
            <select value={l.part_id} onChange={(e) => setBom(bom.map((x, j) => (j === i ? { ...x, part_id: e.target.value } : x)))}>
              <option value="">Part…</option>
              {parts.map((pt) => <option key={pt.id} value={pt.id}>{partCategoryLabel(pt.category)} · {pt.name}</option>)}
            </select>
            <input type="number" min={1} step={1} value={l.qty} style={{ width: 80 }} aria-label="Quantity"
              onChange={(e) => setBom(bom.map((x, j) => (j === i ? { ...x, qty: e.target.value } : x)))} />
            <button type="button" className="btn small ghost" onClick={() => setBom(bom.filter((_, j) => j !== i))}>Remove</button>
          </div>
        ))}
        <button type="button" className="btn small ghost" style={{ marginTop: 6 }} onClick={() => setBom([...bom, { part_id: "", qty: "1" }])}>Add a part</button>
      </div>
      <div className="row">
        <button className="btn" disabled={busy}>{p ? "Save product" : "Add product"}</button>
        <button type="button" className="btn ghost" onClick={onCancel}>Cancel</button>
      </div>
    </form>
  );
}
