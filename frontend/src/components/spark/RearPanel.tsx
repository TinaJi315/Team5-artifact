"use client";

import s from "./spark-parts.module.css";

// The ports on the back of the Spark, drawn in the order they really are, left to right:
// the motherboard (ASRock B760M Pro-A/D4) on top, the graphics card (PNY RTX 5060) below.

export type PortGroup = "gpu" | "boardVideo" | "usb2" | "usb3" | "lan" | "audio";

// connector outlines, so each port looks like the plug that goes in it
const hdmi = (x: number, y: number, w: number, h: number) =>
  `M${x} ${y}h${w}v${h * 0.55}l${-h * 0.45} ${h * 0.45}h${-(w - h * 0.9)}l${-h * 0.45} ${-h * 0.45}Z`;
const dp = (x: number, y: number, w: number, h: number) => {
  const c = h * 0.45;
  return `M${x} ${y}h${w}v${h}h${-(w - c)}l${-c} ${-c}Z`;
};
const box = (x: number, y: number, w: number, h: number, r = 2) =>
  `M${x + r} ${y}h${w - 2 * r}q${r} 0 ${r} ${r}v${h - 2 * r}q0 ${r} ${-r} ${r}h${-(w - 2 * r)}q${-r} 0 ${-r} ${-r}v${-(h - 2 * r)}q0 ${-r} ${r} ${-r}Z`;

type P = { group: PortGroup; on: PortGroup | null; off?: boolean };

function Port({ d, group, on, off, tongue }: P & { d: string; tongue?: [number, number, number, number] }) {
  const state = on === group ? (off ? "off" : "on") : "idle";
  return (
    <g className={s.port} data-state={state} data-group={group}>
      <path d={d} className={s.shape} />
      {tongue && <rect x={tongue[0]} y={tongue[1]} width={tongue[2]} height={tongue[3]} className={s.tongue} />}
    </g>
  );
}

function UsbA({ x, y, ...p }: P & { x: number; y: number }) {
  return <Port d={box(x, y, 46, 18)} tongue={[x + 5, y + 4, 36, 5]} {...p} />;
}

function Jack({ cx, cy, ring, on }: { cx: number; cy: number; ring: string; on: PortGroup | null }) {
  return (
    <g className={s.jack} data-state={on === "audio" ? "on" : "idle"}>
      <circle cx={cx} cy={cy} r={14} fill={ring} />
      <circle cx={cx} cy={cy} r={6} className={s.hole} />
    </g>
  );
}

function Label({ x, y, children }: { x: number; y: number; children: string }) {
  return <text x={x} y={y} className={s.portLabel}>{children}</text>;
}

export default function RearPanel({ on }: { on: PortGroup | null }) {
  const vents = [];
  for (let r = 0; r < 3; r++)
    for (let c = 0; c < 16; c++) {
      const x = 64 + c * 28 + (r % 2) * 14;
      const y = 228 + r * 16;
      vents.push(<path key={`${r}-${c}`} d={r % 2 ? `M${x} ${y}l7 11h-14Z` : `M${x - 7} ${y}h14l-7 11Z`} className={s.vent} />);
    }

  return (
    <svg className={s.rear} viewBox="0 0 560 360" role="img" aria-label="The ports on the back of the Spark">
      {/* motherboard */}
      <text x="12" y="14" className={s.stripLabel}>Motherboard</text>
      <rect x="10" y="22" width="540" height="150" rx="8" className={s.shield} />

      <Port d={hdmi(28, 140, 58, 20)} group="boardVideo" on={on} off />
      <Label x={57} y={190}>HDMI</Label>

      <UsbA x={108} y={42} group="usb2" on={on} />
      <UsbA x={108} y={72} group="usb2" on={on} />
      <g className={s.ps2}>
        <circle cx={131} cy={136} r={17} fill="#5b4b9a" />
        <path d="M131 119a17 17 0 0 1 0 34Z" fill="#3e8a5a" />
        <circle cx={131} cy={136} r={7} className={s.hole} />
      </g>
      <Label x={131} y={190}>USB 2.0 · PS/2</Label>

      <Port d={dp(190, 138, 60, 22)} group="boardVideo" on={on} off />
      <Label x={220} y={190}>DisplayPort</Label>
      {on === "boardVideo" && (
        <g className={s.cross}>
          <line x1="22" y1="128" x2="92" y2="168" /><line x1="92" y1="128" x2="22" y2="168" />
          <line x1="184" y1="128" x2="256" y2="168" /><line x1="256" y1="128" x2="184" y2="168" />
        </g>
      )}

      <UsbA x={282} y={106} group="usb3" on={on} />
      <Port d={box(287, 140, 36, 13, 6.5)} group="usb3" on={on} />
      <Label x={305} y={190}>USB 3 · USB-C</Label>

      <Port d={box(368, 36, 50, 42, 3)} tongue={[380, 66, 26, 6]} group="lan" on={on} />
      <UsbA x={370} y={100} group="usb3" on={on} />
      <UsbA x={370} y={130} group="usb3" on={on} />
      <Label x={393} y={190}>LAN · USB 3</Label>

      <rect x="462" y="34" width="56" height="130" rx="4" className={s.audioBlock} />
      <Jack cx={490} cy={62} ring="#4a7fc1" on={on} />
      <Jack cx={490} cy={100} ring="#6fb24a" on={on} />
      <Jack cx={490} cy={138} ring="#d0798f" on={on} />
      <Label x={490} y={190}>Audio</Label>

      {/* graphics card */}
      <text x="12" y="212" className={s.stripLabel}>Graphics card</text>
      <rect x="10" y="218" width="540" height="112" rx="8" className={s.bracket} />
      {vents}
      <Port d={dp(70, 286, 78, 28)} group="gpu" on={on} />
      <Port d={dp(180, 286, 78, 28)} group="gpu" on={on} />
      <Port d={dp(290, 286, 78, 28)} group="gpu" on={on} />
      <Port d={hdmi(400, 288, 84, 24)} group="gpu" on={on} />
      <Label x={109} y={348}>DisplayPort</Label>
      <Label x={219} y={348}>DisplayPort</Label>
      <Label x={329} y={348}>DisplayPort</Label>
      <Label x={442} y={348}>HDMI</Label>
    </svg>
  );
}
