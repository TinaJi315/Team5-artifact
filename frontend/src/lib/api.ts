// Thin client for the Go API (proxied at /api by next.config.ts).

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

async function handle<T>(res: Response): Promise<T> {
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(res.status, (data as { error?: string }).error ?? `Request failed (${res.status})`);
  return data as T;
}

export const api = {
  get: <T>(path: string) => fetch(path, { credentials: "same-origin", cache: "no-store" }).then((r) => handle<T>(r)),
  post: <T>(path: string, body?: unknown) =>
    fetch(path, {
      method: "POST",
      credentials: "same-origin",
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    }).then((r) => handle<T>(r)),
  put: <T>(path: string, body: unknown) =>
    fetch(path, {
      method: "PUT",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }).then((r) => handle<T>(r)),
  form: <T>(path: string, form: FormData) =>
    fetch(path, { method: "POST", credentials: "same-origin", body: form }).then((r) => handle<T>(r)),
  del: <T>(path: string) => fetch(path, { method: "DELETE", credentials: "same-origin" }).then((r) => handle<T>(r)),
  /** One file as the multipart field "file". */
  upload: <T>(path: string, file: File) => {
    const form = new FormData();
    form.append("file", file);
    return api.form<T>(path, form);
  },
};

export function money(cents: number | null | undefined, opts: { whole?: boolean } = {}) {
  if (cents == null) return "—";
  return (cents / 100).toLocaleString("en-CA", {
    style: "currency",
    currency: "CAD",
    maximumFractionDigits: opts.whole ? 0 : 2,
    minimumFractionDigits: opts.whole ? 0 : 2,
  });
}

export function ago(iso: string) {
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  if (s < 86400 * 7) return `${Math.floor(s / 86400)}d ago`;
  return new Date(iso).toLocaleDateString("en-CA");
}

/** Short date like 2026-11-28; "—" when there is none. */
export const date = (iso: string | null | undefined) => (iso ? new Date(iso).toLocaleDateString("en-CA") : "—");

/** Integer cents to a dollars string for a form input ("12.50"). */
export const centsToDollars = (c: number) => (c / 100).toFixed(2);

export function storage(gb: number | null | undefined) {
  if (gb == null) return "—";
  return gb >= 1000 ? `${+(gb / 1000).toFixed(gb % 1000 ? 2 : 0)}TB` : `${gb}GB`;
}

// ---- types mirroring the Go API (backend/internal/server) ----

export type Role = "user" | "staff" | "admin";
export const isStaff = (u: { role: Role } | null | undefined) => !!u && (u.role === "staff" || u.role === "admin");

export type User = { id: number; email: string; display_name: string; role: Role };

export type Me = {
  user: User | null;
  unread_notifications?: number;
  store_name?: string;
  forum_rules_accepted?: boolean;
};

export type Notification = {
  id: number;
  kind: string;
  payload: Record<string, unknown>;
  read: boolean;
  created_at: string;
};

export type PublicSettings = { store_name: string; fee_percent: number; used_guarantee_days: number };

export type HwModel = { id: number; kind: "cpu" | "gpu"; name: string; score: number | null; source: string };

export type TestResult = { pass: boolean | null; note: string };
/** A null result means "not present" (only wifi may be null). */
export type TestSheet = Record<string, TestResult | null>;

export type Grade = "A" | "B" | "C";

/** GET /api/used/listings[/id]: staff-tested specs only. */
export type UsedListing = {
  id: number;
  cpu: string;
  gpu: string;
  ram_gb: number;
  storage_gb: number;
  grade: Grade;
  condition_notes: string;
  tests: TestSheet | null;
  photos: string[];
  price_cents: number;
  listed_at: string | null;
  guarantee_days: number;
  status: "listed" | "reserved";
};

/** GET /api/used/tickets */
export type BuyTicket = {
  id: number;
  min_cpu_id: number;
  min_cpu: string;
  min_gpu_id: number;
  min_gpu: string;
  min_ram_gb: number;
  min_storage_gb: number;
  max_cents: number;
  status: "open" | "closed";
  created_at: string;
  matches: number;
};

export type ConsignmentStatus =
  | "applied" | "rejected" | "accepted_for_intake" | "received" | "testing" | "tested" | "price_proposed"
  | "countered" | "listed" | "reserved" | "sold" | "payout_recorded" | "return_requested" | "returned";

export type Event = { status: string; note: string; created_at: string };

export type ConsignmentFile = { id: number; slot: string; path: string };

/** Seller view: staff-only fields are absent. The staff view adds the seller_* and price_refs fields. */
export type Consignment = {
  id: number;
  status: ConsignmentStatus;
  description: string;
  city: string;
  handoff: "dropoff" | "ship";
  phone: string;
  review_note: string;
  intake_instructions: string;
  received_at: string | null;
  arrival_condition: string;
  cpu_id: number | null;
  cpu_name: string | null;
  gpu_id: number | null;
  gpu_name: string | null;
  ram_gb: number | null;
  storage_gb: number | null;
  grade: Grade | null;
  condition_notes: string;
  tests: TestSheet | null;
  proposed_cents: number | null;
  counter_cents: number | null;
  counter_used: boolean;
  final_cents: number | null;
  price_cents: number | null;
  fee_percent: number;
  fee_cents: number | null;
  payout_cents: number | null;
  listed_at: string | null;
  created_at: string;
  updated_at: string;
  events?: Event[];
  files?: ConsignmentFile[];
  seller_email?: string;
  seller_name?: string;
  price_refs?: { used_gpu_cents: number | null; new_pc: { slug: string; name: string; price_cents: number } | null };
};

export type ShipTo = {
  ship_name: string;
  ship_line1: string;
  ship_line2: string;
  ship_city: string;
  ship_province: string;
  ship_postal_code: string;
  ship_phone: string;
};

export type SavedAddress = ShipTo & { id: number };

export type UsedReturn = {
  reason: string;
  photos: string[];
  decision: string;
  decision_note: string;
  created_at: string;
  decided_at: string | null;
};

export type UsedOrderStatus =
  | "placed" | "shipped" | "delivered" | "return_requested" | "return_approved" | "returned" | "cancelled";

export type UsedOrder = {
  id: number;
  user_id?: number;
  customer?: string;
  consignment_id: number;
  title: string;
  status: UsedOrderStatus;
  price_cents: number;
  ship: ShipTo;
  carrier: string;
  tracking_number: string | null;
  created_at: string;
  delivered_at: string | null;
  return_deadline: string | null;
  return: UsedReturn | null;
  events?: Event[];
};

export type Payout = {
  consignment_id: number;
  status: string;
  title: string;
  seller_name: string;
  seller_email: string;
  order_id: number | null;
  order_status: string | null;
  final_cents: number;
  fee_percent: number;
  fee_cents: number;
  payout_cents: number;
  delivered_at: string | null;
  payable_from: string | null;
  open_return: boolean;
  payable: boolean;
  payout_recorded_at: string | null;
};

export type PartCategory = "cpu" | "gpu" | "ram" | "storage" | "motherboard" | "psu" | "case" | "cooler" | "other";

export type ProductSpec = { category: PartCategory; name: string; qty: number };

export type Product = {
  id: number;
  slug: string;
  name: string;
  tagline: string;
  price_cents: number;
  warranty_months: number;
  build_days: number;
  active: boolean;
  photos: string[] | null;
  availability?: "in_stock" | "built_to_order";
  specs?: ProductSpec[];
};

export type ShopOrderStatus = "placed" | "building" | "shipped" | "delivered" | "cancelled";

export type ShopOrder = {
  id: number;
  user_id?: number;
  customer?: string;
  product: string;
  product_slug: string;
  status: ShopOrderStatus;
  price_cents: number;
  ship: ShipTo;
  carrier: string;
  tracking_number: string | null;
  created_at: string;
  delivered_at: string | null;
  waiting_on_parts?: boolean;
  events?: Event[];
};

export type ThreadStatus = "open" | "contacted" | "solved";
export type ThreadCategory = "tech" | "warranty" | "order" | "consignment";
export const CATEGORY_LABEL: Record<string, string> = {
  tech: "Tech help",
  warranty: "Warranty",
  order: "Order",
  consignment: "Consignment",
};

export type Reply = { id: number; author: string; body: string; is_staff: boolean; created_at: string };

export type Thread = {
  id: number;
  author: string;
  category: ThreadCategory;
  title: string;
  body: string;
  status: ThreadStatus;
  solved_reply_id: number | null;
  replies: number;
  created_at: string;
  updated_at: string;
  reply_list?: Reply[];
  author_email?: string; // staff only
  link?: { type: "shop_order" | "used_order" | "consignment"; id: number; status: string; summary: string }; // staff only
};

/** GET /api/admin/products: a product with its BOM (part ids included). */
export type AdminProduct = Product & { parts: { part_id: number; category: PartCategory; name: string; qty: number }[] };

export type ReorderHint = { supplier_id: number; supplier: string; price_cents: number; qty: number };

export type Part = {
  id: number;
  name: string;
  category: PartCategory;
  hw_model_id: number | null;
  sku: string | null;
  on_hand: number;
  reserved: number;
  low_level: number;
  available: number;
  low: boolean;
  reorder_hint: ReorderHint | null;
};

export type SupplierPrice = { part_id: number; part: string; price_cents: number; lead_days: number };
export type Supplier = { id: number; name: string; contact: string; notes: string; prices: SupplierPrice[] };

export type PurchaseOrderStatus = "draft" | "ordered" | "received" | "cancelled";
export type PurchaseOrderLine = {
  id: number;
  part_id: number;
  part: string;
  qty: number;
  unit_cost_cents: number;
  qty_received: number;
};
export type PurchaseOrder = {
  id: number;
  supplier_id: number;
  supplier: string;
  status: PurchaseOrderStatus;
  note: string;
  created_at: string;
  ordered_at: string | null;
  received_at: string | null;
  total_cents: number;
  lines: PurchaseOrderLine[];
};

export type StockMovement = {
  id: number;
  kind: "received" | "reserved" | "released" | "consumed" | "adjusted";
  d_on_hand: number;
  d_reserved: number;
  reason: string;
  user_id: number | null;
  user: string | null;
  shop_order_id: number | null;
  po_line_id: number | null;
  created_at: string;
};

// Consignment file slots (staff slots plus the seller's own photos).
export const SLOT_LABELS: Record<string, string> = {
  seller_photo: "Seller photo",
  test_cpu: "CPU stress test",
  test_gpu: "GPU stress test",
  test_benchmark: "Benchmark score",
  photo_front: "Front",
  photo_side: "Side panel",
  photo_inside: "Inside",
  photo_ports: "Ports",
};

/** Dollars typed in a form to integer cents; NaN when it isn't a number. */
export function dollarsToCents(v: string) {
  const n = Number(v.replace(/[$,\s]/g, ""));
  return Number.isFinite(n) && v.trim() !== "" ? Math.round(n * 100) : NaN;
}

/** "ssd_health" -> "Ssd health" for test sheet keys. */
export const testLabel = (k: string) => {
  const s = k.replace(/_/g, " ");
  return s.charAt(0).toUpperCase() + s.slice(1);
};

export const availabilityText = (p: Pick<Product, "availability" | "build_days">) =>
  p.availability === "in_stock" ? "In stock" : `Built to order — ships in about ${p.build_days} days`;

/** GET /api/used/market: open buy tickets by budget and listed PCs by price, like an order book. */
export type MarketLevel = { cents: number; count: number };
export type MarketSide = { total: number; levels: MarketLevel[]; rest: MarketLevel | null };
export type Market = { buyers: MarketSide; sellers: MarketSide };
