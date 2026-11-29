// One place for every status label and colour, so list pages and detail pages agree.
type Tone = "" | "ok" | "warn" | "bad" | "accent";

const STATUS: Record<string, [string, Tone]> = {
  // shop orders
  placed: ["Placed", ""],
  building: ["Building and testing", "accent"],
  shipped: ["Shipped", "accent"],
  delivered: ["Delivered", "ok"],
  cancelled: ["Cancelled", "bad"],
  // used orders (placed, shipped, delivered, cancelled shared above)
  return_requested: ["Return requested", "warn"],
  return_approved: ["Return approved", "warn"],
  returned: ["Returned", ""],
  // consignments
  applied: ["Applied", ""],
  rejected: ["Not accepted", "bad"],
  accepted_for_intake: ["Accepted, send it in", "accent"],
  received: ["Received", "accent"],
  testing: ["Being tested", "accent"],
  tested: ["Tested", "accent"],
  price_proposed: ["Price proposed", "warn"],
  countered: ["Counter-offer sent", "warn"],
  listed: ["Listed", "ok"],
  reserved: ["Reserved", "accent"],
  sold: ["Sold", "ok"],
  payout_recorded: ["Paid out", "ok"],
  // buy tickets
  open: ["Open", "ok"],
  closed: ["Closed", ""],
  // support threads
  contacted: ["We contacted you", "accent"],
  solved: ["Solved", "ok"],
  // purchase orders
  draft: ["Draft", ""],
  ordered: ["Ordered", "accent"],
};

export const statusLabel = (s: string) => STATUS[s]?.[0] ?? s.replace(/_/g, " ");

export default function StatusTag({ status }: { status: string }) {
  const [label, tone] = STATUS[status] ?? [statusLabel(status), ""];
  return <span className={`tag ${tone}`.trim()}>{label}</span>;
}
