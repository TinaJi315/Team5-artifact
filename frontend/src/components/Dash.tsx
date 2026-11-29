"use client";

import { useCallback, useEffect, useState } from "react";
import { api } from "@/lib/api";
import { ORDER_ACTION } from "@/lib/staff";
import { useMe } from "@/lib/me";

/**
 * Loads one staff endpoint and runs actions against it. `run` clears the error, marks busy, awaits the action,
 * reloads and returns true; on failure it shows the API's message and returns false.
 */
export function useStaffData<T>(path: string) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      setData(await api.get<T>(path));
    } catch (e) {
      setError((e as Error).message);
    }
  }, [path]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- fetch on mount and when the path changes
    load();
  }, [load]);

  const run = useCallback(
    async (fn: () => Promise<unknown>) => {
      setBusy(true);
      setError("");
      try {
        await fn();
        await load();
        return true;
      } catch (e) {
        setError((e as Error).message);
        return false;
      } finally {
        setBusy(false);
      }
    },
    [load],
  );

  return { data, error, busy, run };
}

/** The action runner useStaffData returns, for passing to sub-components. */
export type Run = (fn: () => Promise<unknown>) => Promise<boolean>;

/** Users and Settings: admin only. The layout has already checked for staff. */
export function AdminOnly({ title, children }: { title: string; children: React.ReactNode }) {
  const { user } = useMe();
  if (user?.role !== "admin")
    return (
      <div className="stack">
        <h1>{title}</h1>
        <div className="notice">Only an admin can use this page.</div>
      </div>
    );
  return <>{children}</>;
}

/** Status filter tabs: [value, label] pairs; "" means all. */
export function Tabs({ tabs, value, onChange, counts }: {
  tabs: [string, string][];
  value: string;
  onChange: (v: string) => void;
  counts?: Record<string, number>;
}) {
  return (
    <div className="tabs" role="tablist">
      {tabs.map(([v, label]) => (
        <button key={v} role="tab" aria-selected={value === v} onClick={() => onChange(v)}>
          {label}
          {counts && counts[v] ? <> <span className="badge">{counts[v]}</span></> : null}
        </button>
      ))}
    </div>
  );
}

/** How many items have each key, for the Tabs badges. */
export function countBy<T>(items: readonly T[], key: (item: T) => string) {
  const counts: Record<string, number> = {};
  for (const it of items) counts[key(it)] = (counts[key(it)] ?? 0) + 1;
  return counts;
}

export { Loading } from "./Loading";

/**
 * Status buttons for one order (shop or used). Shipping asks for a tracking number; cancelling asks to confirm.
 * onMove gets the new status plus the optional note and tracking number.
 */
export function OrderActions({ next, busy, onMove }: {
  next: string[];
  busy: boolean;
  onMove: (status: string, extra: { note: string; tracking_number: string }) => void;
}) {
  const [note, setNote] = useState("");
  const [tracking, setTracking] = useState("");
  if (!next.length) return null;
  const press = (to: string) => {
    if (to === "shipped" && !tracking.trim()) return alert("Enter the tracking number first.");
    if (to === "cancelled" && !confirm("Cancel this order? The customer is notified.")) return;
    onMove(to, { note, tracking_number: tracking });
  };
  return (
    <div className="inline-form">
      {next.includes("shipped") && (
        <input placeholder="Tracking number" value={tracking} onChange={(e) => setTracking(e.target.value)} maxLength={100} />
      )}
      <input placeholder="Note (optional)" value={note} onChange={(e) => setNote(e.target.value)} maxLength={2000} />
      {next.map((to) => (
        <button key={to} className={`btn small ${to === "cancelled" ? "ghost" : ""}`} disabled={busy} onClick={() => press(to)}>
          {ORDER_ACTION[to] ?? to}
        </button>
      ))}
    </div>
  );
}
