"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { Suspense, useState } from "react";
import { Loading, useStaffData, type Run } from "@/components/Dash";
import StatusTag, { statusLabel } from "@/components/StatusTag";
import TestSheetView from "@/components/TestSheetView";
import { CONSIGNMENT_STEPS, EventLog, Steps } from "@/components/Timeline";
import {
  api, date, dollarsToCents, money, SLOT_LABELS, storage, testLabel,
  type Consignment, type ConsignmentStatus, type HwModel,
} from "@/lib/api";
import { PickError, usePickList } from "@/lib/pick-list";
import { CONSIGN_STAFF_NEXT, CONSIGN_WAITING, feePreview, STAFF_SLOTS, TEST_KEYS } from "@/lib/staff";

type Move = (to: ConsignmentStatus, extra?: Record<string, unknown>) => Promise<boolean>;

function Detail() {
  const { id } = useParams<{ id: string }>();
  const { data: c, error, busy, run } = useStaffData<Consignment>(`/api/admin/consignments/${id}`);

  if (!c) return <Loading error={error} />;

  const move: Move = (to, extra = {}) => run(() => api.post(`/api/admin/consignments/${id}`, { to, ...extra }));
  const next = CONSIGN_STAFF_NEXT[c.status] ?? [];
  const sellerPhotos = c.files?.filter((f) => f.slot === "seller_photo") ?? [];
  const staffFiles = c.files?.filter((f) => f.slot !== "seller_photo") ?? [];

  return (
    <div className="stack">
      <p className="small"><Link href="/dashboard/used/intake">← Intake & testing</Link></p>
      <div className="row between">
        <h1 style={{ margin: 0 }}>
          #{c.id} {c.cpu_name && c.gpu_name ? `${c.cpu_name} · ${c.gpu_name}` : "Consignment"}
        </h1>
        <StatusTag status={c.status} />
      </div>
      <Steps steps={CONSIGNMENT_STEPS} status={c.status} />
      {error && <div className="error">{error}</div>}

      {/* only the moves the API allows staff from this status */}
      {next.length > 0 ? (
        <div className="card stack">
          <h2>Next step</h2>
          {next.includes("accepted_for_intake") && <AcceptForm c={c} busy={busy} move={move} />}
          {next.includes("rejected") && <ReasonForm label="Turn it down" to="rejected" field="Reason (the seller sees it)" required confirmText="Turn down this application?" busy={busy} move={move} />}
          {next.includes("received") && <ArrivalForm busy={busy} move={move} />}
          {next.includes("testing") && (
            <div className="row">
              <button className="btn" disabled={busy} onClick={() => move("testing")}>Start testing</button>
            </div>
          )}
          {next.includes("tested") && <TestSheetForm key={c.updated_at} c={c} busy={busy} run={run} move={move} />}
          {next.includes("price_proposed") && c.status === "tested" && <ProposalForm c={c} busy={busy} move={move} />}
          {next.includes("listed") && <CounterAnswer c={c} busy={busy} move={move} />}
          {next.includes("return_requested") && (
            <ReasonForm label="Send it back to the seller" to="return_requested" field="Why (the seller sees it)"
              confirmText="Send this PC back to the seller? There will be no listing and no payout." busy={busy} move={move} secondary />
          )}
          {next.includes("returned") && (
            <ReasonForm label="Mark returned to the seller" to="returned" field="Note (optional)"
              confirmText="Confirm the PC has been handed or shipped back to the seller?" busy={busy} move={move} />
          )}
        </div>
      ) : (
        CONSIGN_WAITING[c.status] && <div className="notice">{CONSIGN_WAITING[c.status]}</div>
      )}

      {c.status === "testing" && <SlotUploads c={c} busy={busy} run={run} />}

      {c.price_cents != null && c.status !== "countered" && (
        <div className="card flat">
          <h3>{c.status === "price_proposed" ? "Proposed price" : "Price"}</h3>
          <Breakdown c={c} />
        </div>
      )}

      <div className="card flat">
        <h3>Seller and application</h3>
        <p className="small">
          {c.seller_name} · <a href={`mailto:${c.seller_email}`}>{c.seller_email}</a> · {c.phone}
          <br />
          {c.city} · {c.handoff === "ship" ? "Ships it in" : "Drops it off"} · applied {date(c.created_at)}
        </p>
        <p style={{ whiteSpace: "pre-wrap" }}>{c.description}</p>
        {sellerPhotos.length > 0 && <Thumbs files={sellerPhotos} />}
        {c.review_note && <p className="small"><b>Reason given:</b> {c.review_note}</p>}
        {c.intake_instructions && <p className="small" style={{ whiteSpace: "pre-wrap" }}><b>Intake instructions:</b> {c.intake_instructions}</p>}
        {c.received_at && (
          <p className="small"><b>Received</b> {date(c.received_at)}: {c.arrival_condition}</p>
        )}
      </div>

      {c.status !== "testing" && c.grade && (
        <div className="card flat">
          <h3>Tested specs · Grade {c.grade}</h3>
          <p className="small">{c.cpu_name} · {c.gpu_name} · {c.ram_gb}GB RAM · {storage(c.storage_gb)}</p>
          {c.condition_notes && <p>{c.condition_notes}</p>}
          <TestSheetView tests={c.tests} />
        </div>
      )}

      {c.status !== "testing" && staffFiles.length > 0 && (
        <div className="card flat">
          <h3>Photos and test screenshots</h3>
          <Thumbs files={staffFiles} />
        </div>
      )}

      <div className="card flat">
        <h3>History</h3>
        <EventLog events={c.events} />
      </div>
    </div>
  );
}

function Thumbs({ files }: { files: NonNullable<Consignment["files"]> }) {
  return (
    <div className="thumbs">
      {files.map((f) => (
        <a key={f.id} href={f.path} target="_blank" rel="noreferrer" className="small">
          {/* eslint-disable-next-line @next/next/no-img-element -- uploaded files served by the API */}
          <img className="thumb" src={f.path} alt={SLOT_LABELS[f.slot] ?? f.slot} />
          {SLOT_LABELS[f.slot] ?? f.slot}
        </a>
      ))}
    </div>
  );
}

// Fee and payout as the API computed them for the price in play.
function Breakdown({ c }: { c: Consignment }) {
  return (
    <table>
      <tbody>
        <tr><td>Sale price</td><td className="num"><strong>{money(c.price_cents)}</strong></td></tr>
        <tr><td>Fee ({c.fee_percent}%)</td><td className="num">{c.fee_cents != null ? `− ${money(c.fee_cents)}` : "—"}</td></tr>
        <tr><td>Seller receives</td><td className="num"><strong>{money(c.payout_cents)}</strong></td></tr>
      </tbody>
    </table>
  );
}

function AcceptForm({ c, busy, move }: { c: Consignment; busy: boolean; move: Move }) {
  const [text, setText] = useState(c.intake_instructions);
  return (
    <form onSubmit={(e) => { e.preventDefault(); move("accepted_for_intake", { intake_instructions: text }); }}>
      <label className="field">
        <span>Intake instructions for the seller ({c.handoff === "ship" ? "ship-to address" : "drop-off address and time"})</span>
        <textarea value={text} onChange={(e) => setText(e.target.value)} required maxLength={2000} style={{ minHeight: 80 }} />
      </label>
      <button className="btn" disabled={busy}>Accept for intake</button>
    </form>
  );
}

function ArrivalForm({ busy, move }: { busy: boolean; move: Move }) {
  const [text, setText] = useState("");
  return (
    <form onSubmit={(e) => { e.preventDefault(); move("received", { arrival_condition: text }); }}>
      <label className="field">
        <span>Condition on arrival</span>
        <textarea value={text} onChange={(e) => setText(e.target.value)} required maxLength={2000} style={{ minHeight: 70 }} />
      </label>
      <button className="btn" disabled={busy}>Mark received</button>
    </form>
  );
}

/** A move with a note; `confirmText` asks first (destructive moves). */
function ReasonForm({ label, to, field, required, confirmText, busy, move, secondary }: {
  label: string; to: ConsignmentStatus; field: string; required?: boolean; confirmText: string;
  busy: boolean; move: Move; secondary?: boolean;
}) {
  const [note, setNote] = useState("");
  return (
    <form onSubmit={(e) => { e.preventDefault(); if (confirm(confirmText)) move(to, { note }); }} className={secondary ? "card flat" : undefined}>
      <label className="field">
        <span>{field}</span>
        <input value={note} onChange={(e) => setNote(e.target.value)} required={required} maxLength={2000} />
      </label>
      <button className={secondary ? "btn ghost" : "btn secondary"} disabled={busy}>{label}</button>
    </form>
  );
}

// ---- testing ----

type TestPick = "" | "pass" | "fail" | "none";

function TestSheetForm({ c, busy, run, move }: { c: Consignment; busy: boolean; run: Run; move: Move }) {
  const cpus = usePickList<HwModel>("/api/admin/hw-models?kind=cpu", "models");
  const gpus = usePickList<HwModel>("/api/admin/hw-models?kind=gpu", "models");
  const [f, setF] = useState(() => ({
    cpu_id: c.cpu_id ? String(c.cpu_id) : "",
    gpu_id: c.gpu_id ? String(c.gpu_id) : "",
    ram_gb: c.ram_gb ? String(c.ram_gb) : "",
    storage_gb: c.storage_gb ? String(c.storage_gb) : "",
    grade: c.grade ?? "",
    condition_notes: c.condition_notes,
  }));
  const [tests, setTests] = useState<Record<string, { pick: TestPick; note: string }>>(() =>
    Object.fromEntries(TEST_KEYS.map((k) => {
      const t = c.tests?.[k];
      const pick: TestPick = t === undefined ? "" : t === null ? "none" : t.pass ? "pass" : "fail";
      return [k, { pick, note: t?.note ?? "" }];
    })),
  );

  const int = (v: string) => (v.trim() === "" ? null : Number(v));
  const body = () => ({
    cpu_id: int(f.cpu_id),
    gpu_id: int(f.gpu_id),
    ram_gb: int(f.ram_gb),
    storage_gb: int(f.storage_gb),
    grade: f.grade || null,
    condition_notes: f.condition_notes,
    // unset checks are left out (the API lists them as missing); "none" is only offered for Wi-Fi
    tests: Object.fromEntries(
      Object.entries(tests).filter(([, t]) => t.pick !== "").map(([k, t]) => [k, t.pick === "none" ? null : { pass: t.pick === "pass", note: t.note }]),
    ),
  });
  const save = () => run(() => api.post(`/api/admin/consignments/${c.id}/test-sheet`, body()));
  const saveAndFinish = async () => {
    if (await save()) await move("tested");
  };

  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) =>
    setF({ ...f, [k]: e.target.value });
  const modelSelect = (k: "cpu_id" | "gpu_id", list: { items: HwModel[]; error: string }) => (
    <>
      <select value={f[k]} onChange={set(k)}>
        <option value="">Pick…</option>
        {list.items.map((m) => <option key={m.id} value={m.id}>{m.name}{m.score == null ? " (no score)" : ""}</option>)}
      </select>
      <PickError error={list.error} />
    </>
  );

  return (
    <form onSubmit={(e) => { e.preventDefault(); save(); }}>
      <h3>Test sheet</h3>
      <div className="form-grid">
        <label className="field"><span>CPU</span>{modelSelect("cpu_id", cpus)}</label>
        <label className="field"><span>GPU</span>{modelSelect("gpu_id", gpus)}</label>
        <label className="field"><span>RAM (GB)</span><input inputMode="numeric" value={f.ram_gb} onChange={set("ram_gb")} /></label>
        <label className="field"><span>Storage (GB)</span><input inputMode="numeric" value={f.storage_gb} onChange={set("storage_gb")} /></label>
        <label className="field"><span>Grade</span>
          <select value={f.grade} onChange={set("grade")}>
            <option value="">Pick…</option>
            <option value="A">A</option><option value="B">B</option><option value="C">C</option>
          </select>
        </label>
      </div>
      <label className="field"><span>Condition notes (shown on the listing)</span>
        <textarea value={f.condition_notes} onChange={set("condition_notes")} maxLength={2000} style={{ minHeight: 60 }} />
      </label>
      <div className="table-wrap">
        <table>
          <thead><tr><th>Check</th><th>Result</th><th>Note</th></tr></thead>
          <tbody>
            {TEST_KEYS.map((k) => (
              <tr key={k}>
                <td>{k === "wifi" ? "Wi-Fi" : testLabel(k)}</td>
                <td style={{ width: 150 }}>
                  <select value={tests[k].pick} onChange={(e) => setTests({ ...tests, [k]: { ...tests[k], pick: e.target.value as TestPick } })}>
                    <option value="">Not done</option>
                    <option value="pass">Pass</option>
                    <option value="fail">Fail</option>
                    {k === "wifi" && <option value="none">No Wi-Fi</option>}
                  </select>
                </td>
                <td>
                  <input value={tests[k].note} maxLength={500} disabled={tests[k].pick === "none"}
                    onChange={(e) => setTests({ ...tests, [k]: { ...tests[k], note: e.target.value } })} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="row" style={{ marginTop: 12 }}>
        <button className="btn secondary" disabled={busy}>Save test sheet</button>
        <button type="button" className="btn" disabled={busy} onClick={saveAndFinish}>Save and mark tested</button>
      </div>
      <p className="mute small" style={{ marginTop: 8 }}>
        Marking tested needs every field, all checks (Wi-Fi may be &ldquo;No Wi-Fi&rdquo;), a listing photo and the CPU and GPU test
        screenshots.
      </p>
    </form>
  );
}

function SlotUploads({ c, busy, run }: { c: Consignment; busy: boolean; run: Run }) {
  const upload = (slot: string) => async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    const input = e.target;
    if (!file) return;
    await run(() => api.upload(`/api/admin/consignments/${c.id}/files/${slot}`, file));
    input.value = "";
  };
  return (
    <div className="card flat">
      <h3>Listing photos and test screenshots</h3>
      <p className="mute small">One image per slot; uploading again replaces it.</p>
      <div className="thumbs">
        {STAFF_SLOTS.map((slot) => {
          const file = c.files?.find((x) => x.slot === slot);
          return (
            <div key={slot} className="small">
              {/* eslint-disable-next-line @next/next/no-img-element -- uploaded files served by the API */}
              {file ? <img className="thumb" src={file.path} alt={SLOT_LABELS[slot]} /> : <div className="thumb" />}
              <b>{SLOT_LABELS[slot]}</b>
              <input type="file" accept="image/*" disabled={busy} onChange={upload(slot)} style={{ padding: 4, fontSize: 12 }} />
            </div>
          );
        })}
      </div>
    </div>
  );
}

// ---- pricing ----

function PriceRefs({ c }: { c: Consignment }) {
  const refs = c.price_refs;
  return (
    <div className="notice small">
      <b>References</b>
      <div>
        Used {c.gpu_name ?? "GPU"} going rate (eBay sold median):{" "}
        {refs?.used_gpu_cents != null ? <b>{money(refs.used_gpu_cents)}</b> : <span className="mute">no tracker data</span>}
      </div>
      <div>
        Cheapest new PC at least as fast:{" "}
        {refs?.new_pc ? (
          <><Link href={`/new/${refs.new_pc.slug}`}>{refs.new_pc.name}</Link> <b>{money(refs.new_pc.price_cents)}</b></>
        ) : (
          <span className="mute">none qualifies</span>
        )}
      </div>
    </div>
  );
}

function ProposalForm({ c, busy, move }: { c: Consignment; busy: boolean; move: Move }) {
  const [price, setPrice] = useState("");
  const [note, setNote] = useState("");
  const [err, setErr] = useState("");
  const cents = dollarsToCents(price);
  const preview = Number.isNaN(cents) ? null : feePreview(cents, c.fee_percent);
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (Number.isNaN(cents)) return setErr("Enter the price in dollars.");
    setErr("");
    move("price_proposed", { proposed_cents: cents, note });
  };
  return (
    <form onSubmit={submit} className="stack">
      <h3>Propose a price</h3>
      <PriceRefs c={c} />
      {err && <div className="error">{err}</div>}
      <div className="form-grid">
        <label className="field"><span>Sale price ($)</span><input inputMode="decimal" value={price} onChange={(e) => setPrice(e.target.value)} required /></label>
        <label className="field"><span>Note to the seller (optional)</span><input value={note} onChange={(e) => setNote(e.target.value)} maxLength={2000} /></label>
      </div>
      <table>
        <tbody>
          <tr><td>Fee ({c.fee_percent}%, current setting)</td><td className="num">{preview ? `− ${money(preview.fee)}` : "—"}</td></tr>
          <tr><td>Seller would receive</td><td className="num"><strong>{preview ? money(preview.payout) : "—"}</strong></td></tr>
        </tbody>
      </table>
      <div><button className="btn" disabled={busy}>Send proposal to the seller</button></div>
    </form>
  );
}

function CounterAnswer({ c, busy, move }: { c: Consignment; busy: boolean; move: Move }) {
  const [note, setNote] = useState("");
  return (
    <div className="stack">
      <h3>The seller countered</h3>
      <p className="small">We proposed {money(c.proposed_cents)}; the seller asks {money(c.counter_cents)}.</p>
      <Breakdown c={c} />
      <PriceRefs c={c} />
      <label className="field"><span>Note to the seller (optional)</span>
        <input value={note} onChange={(e) => setNote(e.target.value)} maxLength={2000} />
      </label>
      <div className="row">
        <button className="btn" disabled={busy} onClick={() => move("listed", { note })}>Accept {money(c.counter_cents)} and list it</button>
        <button className="btn secondary" disabled={busy} onClick={() => move("price_proposed", { note })}>
          Decline, keep our {money(c.proposed_cents)}
        </button>
      </div>
      <p className="mute small">Declining sends our price back: the seller can list at it or have the PC returned ({statusLabel("return_requested").toLowerCase()}).</p>
    </div>
  );
}

export default function ConsignmentAdminPage() {
  return <Suspense fallback={<Loading />}><Detail /></Suspense>;
}
