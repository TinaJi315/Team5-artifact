// Staff-side rules mirrored from the Go API, kept in one place. The API enforces them; these only decide
// which buttons the dashboard shows.

import type { ConsignmentStatus, PartCategory } from "./api";

/** consign.go consignNext, staff rows only (seller and system steps are not staff buttons). */
export const CONSIGN_STAFF_NEXT: Partial<Record<ConsignmentStatus, ConsignmentStatus[]>> = {
  applied: ["accepted_for_intake", "rejected"],
  accepted_for_intake: ["received"],
  received: ["testing"],
  testing: ["tested", "return_requested"],
  tested: ["price_proposed", "return_requested"],
  countered: ["listed", "price_proposed"],
  return_requested: ["returned"],
};

/** What the seller or the system does next, for statuses where staff have nothing to press. */
export const CONSIGN_WAITING: Partial<Record<ConsignmentStatus, string>> = {
  price_proposed: "Waiting for the seller to accept, counter or decline the proposed price.",
  listed: "On sale. It becomes reserved when a buyer orders it; the seller may withdraw it.",
  reserved: "A buyer has ordered it. The used order moves it on (delivered → sold, cancelled → listed).",
  sold: "Sold and delivered. Record the payout on the Payouts page once the guarantee is over.",
  payout_recorded: "Payout recorded. Nothing left to do.",
  rejected: "Not accepted. Nothing left to do.",
  returned: "Sent back to the seller. Nothing left to do.",
};

/** consign.go testKeys; wifi may be null (no Wi-Fi in the PC). */
export const TEST_KEYS = ["boots", "cpu_stress", "gpu_stress", "benchmark", "storage_health", "ports", "wifi"] as const;

/** consign.go staffSlots: listing photos then test screenshots. */
export const STAFF_SLOTS = ["photo_front", "photo_side", "photo_inside", "photo_ports", "test_cpu", "test_gpu", "test_benchmark"];

/** used.go usedStaffNext (returns are decided on their own route). */
export const USED_ORDER_STAFF_NEXT: Record<string, string[]> = {
  placed: ["shipped", "cancelled"],
  shipped: ["delivered"],
  return_approved: ["returned"],
};

/** shop.go shopNext. */
export const SHOP_ORDER_NEXT: Record<string, string[]> = {
  placed: ["building", "cancelled"],
  building: ["shipped", "cancelled"],
  shipped: ["delivered"],
};

/** Button text for an order move. */
export const ORDER_ACTION: Record<string, string> = {
  building: "Start building",
  shipped: "Mark shipped",
  delivered: "Mark delivered",
  cancelled: "Cancel order",
  returned: "Mark returned (PC back with us)",
};

/** Same rounding as the API's feeCents (half up, whole cents); used only to preview a price not yet saved. */
export const feePreview = (priceCents: number, percent: number) => {
  const fee = Math.floor((priceCents * percent + 50) / 100);
  return { fee, payout: priceCents - fee };
};

/** Stock part categories (parts.category CHECK list). */
export const PART_CATEGORIES: [PartCategory, string][] = [
  ["cpu", "CPU"], ["gpu", "GPU"], ["ram", "RAM"], ["storage", "Storage"], ["motherboard", "Motherboard"],
  ["psu", "PSU"], ["case", "Case"], ["cooler", "Cooler"], ["other", "Other"],
];
export const partCategoryLabel = (c: string) => PART_CATEGORIES.find(([k]) => k === c)?.[1] ?? c;

/** Stock log kinds. */
export const MOVEMENT_LABEL: Record<string, string> = {
  received: "Received", reserved: "Reserved", released: "Released", consumed: "Used in a build", adjusted: "Adjusted",
};
