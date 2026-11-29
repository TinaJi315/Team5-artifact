"use client";

import Link from "next/link";
import { useState } from "react";
import { countBy, Loading, Tabs, useStaffData } from "@/components/Dash";
import StatusTag, { statusLabel } from "@/components/StatusTag";
import { ago, money, type Consignment, type ConsignmentStatus } from "@/lib/api";

/** Staff list of consignments for a set of statuses, one tab each. Rows open the consignment page. */
export default function ConsignmentList({ title, intro, statuses }: {
  title: string;
  intro: string;
  statuses: ConsignmentStatus[];
}) {
  const { data, error } = useStaffData<{ consignments: Consignment[] }>("/api/admin/consignments");
  const [tab, setTab] = useState<string>(statuses[0]);
  const counts = countBy(data?.consignments ?? [], (c) => c.status);
  const rows = data?.consignments.filter((c) => c.status === tab) ?? [];

  return (
    <div className="stack">
      <h1>{title}</h1>
      <p className="mute">{intro}</p>
      {statuses.length > 1 && <Tabs tabs={statuses.map((s) => [s, statusLabel(s)])} value={tab} onChange={setTab} counts={counts} />}
      {!data ? <Loading error={error} /> : rows.length === 0 ? <p className="mute">Nothing here.</p> : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr><th>#</th><th>PC</th><th>Seller</th><th>City</th><th>Status</th><th className="num">Price</th><th>Updated</th></tr>
            </thead>
            <tbody>
              {rows.map((c) => (
                <tr key={c.id}>
                  <td><Link href={`/dashboard/used/consignments/${c.id}`}>#{c.id}</Link></td>
                  <td>
                    <Link href={`/dashboard/used/consignments/${c.id}`}>
                      {c.cpu_name && c.gpu_name ? `${c.cpu_name} · ${c.gpu_name}` : c.description.slice(0, 70)}
                    </Link>
                    {c.grade && <span className="mute small"> · Grade {c.grade}</span>}
                  </td>
                  <td>{c.seller_name}<div className="mute small">{c.seller_email}</div></td>
                  <td>{c.city}<div className="mute small">{c.handoff === "ship" ? "Ships it" : "Drops off"}</div></td>
                  <td><StatusTag status={c.status} /></td>
                  <td className="num">{money(c.price_cents)}</td>
                  <td className="mute small">{ago(c.updated_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
