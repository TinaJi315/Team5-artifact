"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Suspense } from "react";
import { PageLoading } from "@/components/Loading";
import { isStaff } from "@/lib/api";
import { useMe } from "@/lib/me";

// Three groups that never share a page: second-hand, new PCs, and shared tools. The flag marks admin-only pages.
const DASH_NAV: { title: string; links: [string, string, boolean?][] }[] = [
  {
    title: "Second-hand",
    links: [
      ["/dashboard/used/applications", "Applications"],
      ["/dashboard/used/intake", "Intake & testing"],
      ["/dashboard/used/listings", "Listings"],
      ["/dashboard/used/orders", "Used orders"],
      ["/dashboard/used/returns", "Returns"],
      ["/dashboard/used/payouts", "Payouts"],
    ],
  },
  {
    title: "New PCs",
    links: [
      ["/dashboard/new/orders", "Orders"],
      ["/dashboard/new/products", "Products"],
      ["/dashboard/new/stock", "Stock"],
      ["/dashboard/new/suppliers", "Suppliers"],
      ["/dashboard/new/purchase-orders", "Purchase orders"],
    ],
  },
  {
    title: "Shared",
    links: [
      ["/dashboard/shared/support", "Support queue"],
      ["/dashboard/shared/hardware", "Hardware list"],
      ["/dashboard/shared/users", "Users", true],
      ["/dashboard/shared/settings", "Settings", true],
    ],
  },
];

// Staff gate and side nav for /dashboard. usePathname is runtime data on dynamic routes, so the shell streams in
// under Suspense.
export default function DashboardShell({ children }: { children: React.ReactNode }) {
  return (
    <Suspense fallback={<PageLoading />}>
      <Shell>{children}</Shell>
    </Suspense>
  );
}

function Shell({ children }: { children: React.ReactNode }) {
  const { user, loading } = useMe();
  const path = usePathname();

  if (!loading && !user)
    return (
      <div className="page narrow">
        <h1>Dashboard</h1>
        <p><Link href={`/login?next=${encodeURIComponent(path)}`}>Log in</Link> with a staff account.</p>
      </div>
    );
  if (!loading && !isStaff(user))
    return (
      <div className="page narrow">
        <h1>Dashboard</h1>
        <div className="notice">The dashboard is for staff only.</div>
      </div>
    );

  // While the session loads, the page is already rendered (hidden) so it is part of the prerender and starts its
  // fetches; the API refuses them for anyone who isn't staff, and the gate above then replaces it.
  return (
    <div className="dash">
      <nav className="dash-nav" aria-label="Dashboard">
        {loading ? <span className="mute">Loading…</span> : DASH_NAV.map((g) => (
          <div key={g.title} className="dash-group">
            <h4>{g.title}</h4>
            {g.links
              .filter(([, , adminOnly]) => !adminOnly || user?.role === "admin")
              .map(([href, label]) => (
                <Link key={href} href={href} aria-current={path === href || path.startsWith(href + "/") ? "page" : undefined}>
                  {label}
                </Link>
              ))}
          </div>
        ))}
      </nav>
      <div className="dash-main" hidden={loading}>{children}</div>
    </div>
  );
}
