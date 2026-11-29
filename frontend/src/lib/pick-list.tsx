import { useEffect, useState } from "react";
import { api } from "./api";

/**
 * A pick-list for a select (parts, suppliers, hardware models): `key` is the array field of the response.
 * A null path loads nothing. On failure `error` says what didn't load, to show next to the select.
 */
export function usePickList<T>(path: string | null, key: string) {
  const [items, setItems] = useState<T[]>([]);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!path) return;
    let live = true;
    api
      .get<Record<string, T[]>>(path)
      .then((r) => {
        if (!live) return;
        setItems(r[key] ?? []);
        setError("");
      })
      .catch((e: Error) => live && setError(`Couldn't load the list: ${e.message}`));
    return () => {
      live = false;
    };
  }, [path, key]);
  return { items, error };
}

/** The pick-list error, shown under its select. */
export function PickError({ error }: { error: string }) {
  return error ? <div className="error small" style={{ margin: "6px 0 0" }}>{error}</div> : null;
}
