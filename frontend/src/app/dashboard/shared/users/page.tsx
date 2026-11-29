"use client";

import { AdminOnly, Loading, useStaffData } from "@/components/Dash";
import { api, type Role, type User } from "@/lib/api";
import { useMe } from "@/lib/me";

function Users() {
  const { user: me } = useMe();
  const { data, error, busy, run } = useStaffData<{ users: User[] }>("/api/admin/users");

  const setRole = (u: User, role: Role) => {
    if (role === u.role) return;
    if (!confirm(`Make ${u.display_name} ${role === "user" ? "a customer" : role}?`)) return;
    run(() => api.post(`/api/admin/users/${u.id}/role`, { role }));
  };

  return (
    <div className="stack">
      <h1>Users</h1>
      <p className="mute">Staff use the dashboard; admins also manage users and settings.</p>
      {data && error && <div className="error">{error}</div>}
      {!data ? <Loading error={error} /> : (
        <div className="table-wrap">
          <table>
            <thead><tr><th>#</th><th>Name</th><th>Email</th><th>Role</th></tr></thead>
            <tbody>
              {data.users.map((u) => (
                <tr key={u.id}>
                  <td className="mute">{u.id}</td>
                  <td>{u.display_name}{u.id === me?.id && <span className="mute small"> (you)</span>}</td>
                  <td>{u.email}</td>
                  <td>
                    <select value={u.role} disabled={busy || u.id === me?.id} onChange={(e) => setRole(u, e.target.value as Role)}
                      style={{ width: "auto", padding: "4px 8px" }} aria-label={`Role for ${u.display_name}`}>
                      <option value="user">Customer</option>
                      <option value="staff">Staff</option>
                      <option value="admin">Admin</option>
                    </select>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

export default function UsersPage() {
  return <AdminOnly title="Users"><Users /></AdminOnly>;
}
