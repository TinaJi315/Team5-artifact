"use client";

import Link from "next/link";
import { isStaff } from "@/lib/api";
import { useLogout, useMe } from "@/lib/me";
import Logo from "./Logo";

export default function Nav() {
  const { user, unread_notifications, store_name } = useMe();
  const logout = useLogout();
  return (
    <nav className="nav">
      <div className="nav-inner">
        <Link href="/" className="brand" aria-label={store_name}><Logo name={store_name} /></Link>
        <div className="links">
          <Link href="/used">Second-hand</Link>
          <Link href="/spark">Spark</Link>
          <Link href="/support">Support</Link>
          {isStaff(user) && <Link href="/dashboard">Dashboard</Link>}
        </div>
        <span className="spacer" />
        {user ? (
          <>
            <Link href="/account">
              Account {unread_notifications ? <span className="badge">{unread_notifications}</span> : null}
            </Link>
            <button className="btn ghost small hide-sm" onClick={logout}>Log out</button>
          </>
        ) : (
          <Link href="/login">Log in</Link>
        )}
      </div>
    </nav>
  );
}
