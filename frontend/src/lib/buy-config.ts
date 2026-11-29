// The Apple-style buy page (/new/<slug>): one section per choice, each with its options.
// Today every section has a single option; the customer still picks it. Options are included in the price.
// image: shown on the left while that section is on screen. Renders from the Blender build
// (2000x1500, black background), copied to public/spark/buy/.

export type BuyOption = { name: string; detail: string };
export type BuySection = {
  key: string;
  title: string; // "Processor"
  question: string; // the line under it, Apple-style
  image: string;
  imageAlt: string;
  options: BuyOption[];
};

export const OVERVIEW_IMAGE = "/spark/buy/overview.jpg";

export const BUY_SECTIONS: Record<string, BuySection[]> = {
  spark: [
    {
      key: "cpu",
      title: "Processor",
      question: "Which processor is right for you?",
      image: "/spark/buy/processor.jpg",
      imageAlt: "The Intel Core i3-14100F in the motherboard socket",
      options: [{ name: "Intel Core i3-14100F", detail: "4 cores, 8 logical processors, up to 4.7 GHz" }],
    },
    {
      key: "gpu",
      title: "Graphics",
      question: "How much graphics power do you need?",
      image: "/spark/buy/graphics.jpg",
      imageAlt: "The RTX 5060 graphics card",
      options: [{ name: "NVIDIA GeForce RTX 5060", detail: "8GB GDDR7, DLSS 4 with Multi Frame Generation" }],
    },
    {
      key: "ram",
      title: "Memory",
      question: "How much memory is right for you?",
      image: "/spark/buy/memory.jpg",
      imageAlt: "The two memory sticks next to the processor cooler",
      options: [{ name: "16GB", detail: "Dual-channel DDR4 3200 MHz, 2×8GB" }],
    },
    {
      key: "ssd",
      title: "Storage",
      question: "How much space do you need?",
      image: "/spark/buy/storage.jpg",
      imageAlt: "The NVMe SSD",
      options: [{ name: "1TB", detail: "PCIe 4.0 NVMe high-speed SSD" }],
    },
    {
      key: "case",
      title: "Case",
      question: "Which look do you want?",
      image: "/spark/buy/case.jpg",
      imageAlt: "The Lian Li A3-mATX case",
      options: [{ name: "Lian Li A3-mATX", detail: "Black, mesh panels" }],
    },
  ],
};
