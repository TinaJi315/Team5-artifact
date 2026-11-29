// The menu is the dashboard's front page: no data here, so no page mixes the two sections.
export default function DashboardHome() {
  return (
    <div className="stack">
      <h1>Dashboard</h1>
      <p className="mute">
        Pick a page from the menu. Second-hand and new-PC work are kept apart; the support queue and the hardware list are
        shared.
      </p>
    </div>
  );
}
