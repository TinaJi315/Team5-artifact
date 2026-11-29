"use client";

import s from "./spark-parts.module.css";

// Side view of the Spark (back of the case on the left, front on the right), with the air moving through it:
// cool air in through the bottom, top and front; warm air out the back, from the processor cooler and the graphics card.
// A diagram, not to scale. DRAFT: confirm the airflow path once the case fans for the build are decided.

const IN = "#4fb3ff";
const OUT = "#ff7a45";

export default function Airflow({ play }: { play: boolean }) {
  return (
    <svg className={s.airflow} data-play={play} viewBox="0 0 520 420" role="img"
      aria-label="Cool air comes in through the bottom, top and front of the case. Warm air from the processor cooler and the graphics card leaves through the back.">
      {/* case */}
      <rect x="70" y="40" width="380" height="300" rx="16" className={s.case} />
      <rect x="70" y="40" width="380" height="300" rx="16" className={s.mesh} />
      {/* motherboard */}
      <rect x="110" y="70" width="230" height="230" rx="6" className={s.board} />
      {/* cpu cooler */}
      <circle cx="210" cy="140" r="34" className={s.part} />
      <circle cx="210" cy="140" r="6" className={s.hub} />
      <text x="210" y="196" className={s.tag}>CPU cooler</text>
      {/* graphics card with two fans facing down */}
      <rect x="110" y="232" width="250" height="40" rx="6" className={s.part} />
      <circle cx="175" cy="272" r="14" className={s.hub} />
      <circle cx="295" cy="272" r="14" className={s.hub} />
      <text x="235" y="257" className={s.tag}>Graphics card</text>
      {/* power supply, top front */}
      <rect x="362" y="56" width="72" height="80" rx="6" className={s.part} />
      <text x="398" y="100" className={s.tag}>PSU</text>

      {/* cool air in: up from the bottom into the graphics card fans, down from the top onto the cooler, in from the front */}
      <g stroke={IN} className={s.flow}>
        <path d="M150 380 C150 340 165 320 175 288" />
        <path d="M300 380 C300 340 295 320 295 288" />
        <path d="M210 0 C210 50 210 80 210 104" />
        <path d="M520 190 C470 190 400 190 362 190" />
      </g>
      {/* warm air out the back: one from the processor cooler, one from the graphics card */}
      <g stroke={OUT} className={s.flow}>
        <path d="M176 140 C130 140 60 140 0 140" />
        <path d="M110 252 C80 252 40 252 0 252" />
      </g>

      {/* legend */}
      <g transform="translate(150 404)">
        <line x1="0" y1="0" x2="26" y2="0" stroke={IN} strokeWidth="3" strokeLinecap="round" />
        <text x="34" y="5" className={s.legendIn}>Cool air in</text>
        <line x1="150" y1="0" x2="176" y2="0" stroke={OUT} strokeWidth="3" strokeLinecap="round" />
        <text x="184" y="5" className={s.legendOut}>Warm air out</text>
      </g>
    </svg>
  );
}
