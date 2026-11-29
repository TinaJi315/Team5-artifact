"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { api } from "@/lib/api";
import { useMe } from "@/lib/me";

// After logging in, go back to ?next=/some/path (same-site paths only).
function nextPath() {
  const n = new URLSearchParams(window.location.search).get("next");
  return n && n.startsWith("/") && !n.startsWith("//") && !n.includes("\\") ? n : "/";
}

export default function AuthForm({ mode }: { mode: "login" | "register" }) {
  const router = useRouter();
  const { refresh } = useMe();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    setBusy(true);
    setError("");
    try {
      await api.post(`/api/auth/${mode}`, {
        email: f.get("email"),
        password: f.get("password"),
        ...(mode === "register" ? { display_name: f.get("display_name") } : {}),
      });
      await refresh();
      router.push(nextPath());
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="page narrow" style={{ maxWidth: 420 }}>
      <h1>{mode === "login" ? "Log in" : "Create your account"}</h1>
      <form className="card" onSubmit={submit}>
        {error && <div className="error">{error}</div>}
        {mode === "register" && (
          <label className="field">
            <span>Display name</span>
            <input name="display_name" required minLength={2} maxLength={40} autoComplete="nickname" />
          </label>
        )}
        <label className="field">
          <span>Email</span>
          <input name="email" type="email" required autoComplete="email" />
        </label>
        <label className="field">
          <span>Password{mode === "register" ? " (at least 10 characters)" : ""}</span>
          <input
            name="password"
            type="password"
            required
            minLength={mode === "register" ? 10 : 1}
            maxLength={72}
            autoComplete={mode === "login" ? "current-password" : "new-password"}
          />
        </label>
        <button className="btn" disabled={busy} style={{ width: "100%" }}>
          {mode === "login" ? "Log in" : "Create account"}
        </button>
      </form>
      <p className="mute small" style={{ marginTop: 16 }}>
        {mode === "login" ? (
          <>New here? <Link href="/register">Create an account</Link></>
        ) : (
          <>Already have an account? <Link href="/login">Log in</Link></>
        )}
      </p>
    </div>
  );
}
