// Content for the Spark's "Learn more" page (/spark).
// DRAFT: every number marked SAMPLE is a placeholder until the Spark has been through our own bench tests.
// Facts that are real: the parts list, the ports (ASRock and PNY spec pages), and UL's RTX 5060 Steel Nomad average.

export type Resolution = "1080p" | "1440p";
export type GameResult = { game: string; settings: string; native: number; frameGen: number };
export type ResolutionView = {
  label: string; // shown in the switch
  pixels: string;
  headline: string; // second line of the section title
  lead: string;
  games: GameResult[];
};

// SAMPLE: average fps. Fortnite has no frame generation, so both numbers are the same.
export const PERFORMANCE: Record<Resolution, ResolutionView> = {
  "1080p": {
    label: "1080p",
    pixels: "1920×1080",
    headline: "Smooth at 1080p.",
    lead: "At 1080p the RTX 5060 runs new games at high settings, and DLSS 4 Frame Generation can multiply the frame rate in games that support it.",
    games: [
      { game: "Cyberpunk 2077", settings: "High, DLSS Quality", native: 78, frameGen: 132 },
      { game: "Black Myth: Wukong", settings: "High, DLSS Quality", native: 64, frameGen: 108 },
      { game: "Alan Wake 2", settings: "Medium, DLSS Quality", native: 58, frameGen: 97 },
      { game: "Call of Duty: Black Ops 6", settings: "High, DLSS Quality", native: 112, frameGen: 176 },
      { game: "Marvel Rivals", settings: "High, DLSS Quality", native: 104, frameGen: 168 },
      { game: "Fortnite", settings: "High, DLSS Quality", native: 141, frameGen: 141 },
    ],
  },
  "1440p": {
    label: "1440p",
    pixels: "2560×1440",
    headline: "Ready for 1440p too.",
    lead: "Step up to a 1440p monitor and the Spark still keeps up: drop a few settings to medium, turn on DLSS, and new games stay smooth.",
    games: [
      { game: "Cyberpunk 2077", settings: "Medium, DLSS Balanced", native: 58, frameGen: 101 },
      { game: "Black Myth: Wukong", settings: "Medium, DLSS Balanced", native: 49, frameGen: 84 },
      { game: "Alan Wake 2", settings: "Low, DLSS Balanced", native: 44, frameGen: 76 },
      { game: "Call of Duty: Black Ops 6", settings: "High, DLSS Balanced", native: 86, frameGen: 138 },
      { game: "Marvel Rivals", settings: "Medium, DLSS Balanced", native: 82, frameGen: 134 },
      { game: "Fortnite", settings: "High, DLSS Balanced", native: 108, frameGen: 108 },
    ],
  },
};

// SAMPLE: average load while playing Cyberpunk 2077 at the settings above
export const LOAD = { gpu: 98, cpu: 64 };

// SAMPLE: highest temperature during the 1-hour stability run, room at 22 °C
export const TEMPS = { cpu: 71, gpu: 68 };

export type TestResult = { name: string; what: string; result: string; sample: boolean };

export const TESTS: TestResult[] = [
  { name: "3DMark Steel Nomad", what: "Graphics score", result: "3,180", sample: true },
  { name: "3DMark Time Spy", what: "Overall score", result: "10,900", sample: true },
  { name: "3DMark stress test", what: "20 loops of Steel Nomad, frame-rate stability", result: "98.9% · pass", sample: true },
  { name: "OCCT", what: "1 hour, processor and graphics together", result: "0 errors", sample: true },
  { name: "MemTest86", what: "One full pass of the memory", result: "0 errors", sample: true },
];
// The average Steel Nomad score UL reports for an RTX 5060 (from the price tracker's benchmark table).
export const STEEL_NOMAD_AVG = 3178;

// SAMPLE: measured at the wall
export const POWER = { idle: 48, gaming: 245, max: 290, psu: 650 };
