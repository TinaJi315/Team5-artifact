// The new PC shown at the top of the home page, taking itself apart as you scroll.
// The render is in public/hero/ ({desktop,phone}.mp4, poster_*.webp, hotspots_*.json, parts/<key>.webp).
// Keys match the part keys in hotspots_*.json. The parts are the seeded Spark's parts.
// DRAFT: the "why" lines are placeholders to rewrite.

export type ShowPart = {
  key: string;
  role: string;
  name: string;
  specs: string[];
  why: string;
  trackerId?: number; // price-tracker product: its card shows today's lowest price and the store
  priceNote?: string; // shown instead of a price for parts that aren't sold separately
};

export const HERO_DIR = "/hero";

export const HERO_PARTS: ShowPart[] = [
  {
    key: "cpu",
    trackerId: 3124,
    role: "Processor",
    name: "Intel Core i3-14100F",
    specs: ["4 cores, 8 threads", "LGA1700 socket"],
    why: "Four fast cores keep up with most games at 1080p.",
  },
  {
    key: "gpu",
    trackerId: 2795,
    role: "Graphics card",
    name: "PNY RTX 5060 Dual Fan 8GB",
    specs: ["8GB GDDR7", "DLSS 4"],
    why: "Plays new games at 1080p on high settings.",
  },
  {
    key: "ram",
    trackerId: 4030,
    role: "Memory",
    name: "T-Force Delta RGB 16GB (2×8GB)",
    specs: ["DDR4-3200 CL16", "XMP turned on"],
    why: "16GB in two sticks, set to its rated speed before it ships.",
  },
  {
    key: "ssd",
    trackerId: 3223,
    role: "Storage",
    name: "Kingston NV3 1TB",
    specs: ["PCIe 4.0 NVMe", "Up to 6,000 MB/s read"],
    why: "Room for Windows and several big games.",
  },
  {
    key: "motherboard",
    trackerId: 9027,
    role: "Motherboard",
    name: "ASRock B760M Pro-A/D4",
    specs: ["B760 chipset", "Micro-ATX", "DDR4"],
    why: "Everything this build needs, with room to upgrade later.",
  },
  {
    key: "cooler",
    priceNote: "Comes in the box with the processor.",
    role: "CPU cooler",
    name: "Intel Laminar RM1",
    specs: ["Comes with the processor"],
    why: "Keeps the i3 cool and quiet under load.",
  },
  {
    key: "psu",
    trackerId: 15690,
    role: "Power supply",
    name: "Corsair CX650M",
    specs: ["650W", "Semi-modular"],
    why: "Plenty of power, with headroom for a bigger graphics card later.",
  },
  {
    key: "case",
    trackerId: 26676,
    role: "Case",
    name: "Lian Li A3-mATX",
    specs: ["Micro-ATX", "Mesh panels"],
    why: "Small, well made, and breathes well.",
  },
];
