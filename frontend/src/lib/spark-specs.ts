// Tech specs for the Spark (/spark/specs). From the price tracker's spec tables (maker pages, TechPowerUp for the chip).
// DRAFT: the operating system line depends on whether Windows ships installed (not decided yet).

export type SpecGroup = { title: string; items: { name: string; lines: string[] }[]; note?: string };

export const SPECS: SpecGroup[] = [
  {
    title: "Processor",
    items: [{ name: "Intel Core i3-14100F", lines: ["4 cores", "8 logical processors", "Up to 4.7 GHz", "12MB cache"] }],
  },
  {
    title: "Graphics",
    items: [{
      name: "NVIDIA GeForce RTX 5060",
      lines: [
        "8GB GDDR7",
        "3,840 CUDA cores",
        "Up to 2,535 MHz",
        "5th-generation Tensor cores",
        "4th-generation RT cores",
        "DLSS 4 with Multi Frame Generation",
        "Up to 4 screens",
      ],
    }],
  },
  {
    title: "Memory",
    items: [{ name: "Dual-channel DDR4 3200 MHz", lines: ["2×8GB"] }],
  },
  {
    title: "Storage",
    items: [{ name: "PCIe 4.0 NVMe high-speed SSD", lines: ["1TB capacity", "Up to 6,000 MB/s read"] }],
  },
  {
    title: "Motherboard",
    items: [{ name: "Intel B760", lines: ["Micro-ATX"] }],
  },
  {
    title: "Ports",
    items: [
      { name: "Video output", lines: ["3 DisplayPort 2.1b", "1 HDMI 2.1b"] },
      { name: "Back", lines: ["1 USB-C", "3 USB 3.2", "2 USB 2.0", "2.5 Gb Ethernet", "3 audio jacks"] },
      { name: "Front", lines: ["1 USB-C", "2 USB-A"] },
    ],
  },
  {
    title: "Networking",
    items: [{ name: "2.5 Gb Ethernet", lines: [] }],
  },
  {
    title: "Power supply",
    items: [{ name: "650 W", lines: ["80 Plus Bronze", "Semi-modular"] }],
  },
  {
    title: "Case",
    items: [{ name: "Lian Li A3-mATX", lines: ["Length: 443 mm", "Width: 194 mm", "Height: 321.5 mm", "26.3 litres"] }],
  },
  {
    title: "Operating system",
    items: [{ name: "Windows 11", lines: [] }],
  },
];
