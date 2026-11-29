import type { ShipTo } from "@/lib/api";

/** "12 Main St, Apt 4" */
export const streetLine = (s: ShipTo) => `${s.ship_line1}${s.ship_line2 ? `, ${s.ship_line2}` : ""}`;

/** "Toronto, ON M5V 1A1" */
export const cityLine = (s: ShipTo) => `${s.ship_city}, ${s.ship_province} ${s.ship_postal_code}`;

/**
 * A ship-to address. Default: name, street, city and phone on their own lines (for a "Ship to" card).
 * inline: one run of text for staff lists, "Ship to: name, street, city province postal · phone".
 */
export default function ShipAddress({ ship, inline }: { ship: ShipTo; inline?: boolean }) {
  if (inline)
    return (
      <>
        Ship to: {ship.ship_name}, {streetLine(ship)}, {ship.ship_city} {ship.ship_province} {ship.ship_postal_code} · {ship.ship_phone}
      </>
    );
  return (
    <>
      <div>{ship.ship_name}</div>
      <div>{streetLine(ship)}</div>
      <div>{cityLine(ship)}</div>
      <div className="mute small">{ship.ship_phone}</div>
    </>
  );
}
