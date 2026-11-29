/*
 * Traces each part's exact silhouette from a rendered frame, so the hover highlight hugs the product.
 * The render's background is pure black, so "not black" = part. For each part's box we mark those pixels,
 * walk the border between marked and unmarked pixels (marching squares), drop specks, simplify the line,
 * and return an SVG path in frame pixels (same coordinates as hotspots_*.json).
 */

type Box = [number, number, number, number]; // x0, y0, x1, y1 in frame pixels

const THRESHOLD = 2; // brightest channel above this = part. The background is exactly 0; some parts have near-black areas (the PSU label strip is 5–6), so the cut-off sits just above 0
const PAD = 8; // look a little outside the box, which is only approximate
const MIN_AREA = 60; // loops smaller than this (px²) are compression specks or tiny holes
const SIMPLIFY = 0.7; // px: corner points closer than this to a straight line are dropped
// A loop inside another one is a hole. Dark details inside a part (fan blades, the case interior) also come out as
// holes, so only big ones are kept: real see-through gaps like the space between the cooler's tubes and radiator.
const MIN_HOLE = 0.08; // fraction of the part's largest outline

/** paths keyed like `boxes`; a key is missing when nothing was found in its box */
export function traceOutlines(ctx: CanvasRenderingContext2D, size: [number, number], boxes: Record<string, Box>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, box] of Object.entries(boxes)) {
    const x0 = Math.max(0, Math.floor(box[0]) - PAD);
    const y0 = Math.max(0, Math.floor(box[1]) - PAD);
    const x1 = Math.min(size[0], Math.ceil(box[2]) + PAD);
    const y1 = Math.min(size[1], Math.ceil(box[3]) + PAD);
    const w = x1 - x0;
    const h = y1 - y0;
    if (w < 2 || h < 2) continue;
    const px = ctx.getImageData(x0, y0, w, h).data;

    // mask with a one-pixel empty border, so every loop closes
    const W = w + 2;
    const H = h + 2;
    const m = new Uint8Array(W * H);
    for (let y = 0; y < h; y++)
      for (let x = 0; x < w; x++) {
        const i = (y * w + x) * 4;
        if (Math.max(px[i], px[i + 1], px[i + 2]) > THRESHOLD) m[(y + 1) * W + x + 1] = 1;
      }

    // marching squares over cells between pixel centres; each cell adds 0–2 segments between edge midpoints.
    // Points use doubled coordinates so midpoints are integers. Every midpoint touches at most two segments.
    const links = new Map<number, number[]>();
    const K = 4 * W; // key = Y * K + X  (X < 2W)
    const link = (ax: number, ay: number, bx: number, by: number) => {
      const a = ay * K + ax;
      const b = by * K + bx;
      (links.get(a) ?? links.set(a, []).get(a)!).push(b);
      (links.get(b) ?? links.set(b, []).get(b)!).push(a);
    };
    for (let y = 0; y < H - 1; y++)
      for (let x = 0; x < W - 1; x++) {
        const a = m[y * W + x]; // top-left
        const b = m[y * W + x + 1]; // top-right
        const c = m[(y + 1) * W + x + 1]; // bottom-right
        const d = m[(y + 1) * W + x]; // bottom-left
        if (a === b && b === c && c === d) continue;
        const T: [number, number] = [2 * x + 1, 2 * y];
        const R: [number, number] = [2 * x + 2, 2 * y + 1];
        const B: [number, number] = [2 * x + 1, 2 * y + 2];
        const L: [number, number] = [2 * x, 2 * y + 1];
        const cut: [number, number][] = [];
        if (a !== b) cut.push(T);
        if (b !== c) cut.push(R);
        if (c !== d) cut.push(B);
        if (d !== a) cut.push(L);
        if (cut.length === 2) link(...cut[0], ...cut[1]);
        else if (a) {
          // saddle: keep the two marked corners apart
          link(...T, ...L);
          link(...R, ...B);
        } else {
          link(...T, ...R);
          link(...B, ...L);
        }
      }

    // follow the links into closed loops
    const seen = new Set<number>();
    const loops: { pts: [number, number][]; area: number }[] = [];
    for (const start of links.keys()) {
      if (seen.has(start)) continue;
      const loop: [number, number][] = [];
      let prev = -1;
      let cur = start;
      while (!seen.has(cur)) {
        seen.add(cur);
        // back to frame pixels: doubled grid -> cell space (-1 border, +0.5 pixel centre) -> frame
        loop.push([x0 + (cur % K) / 2 - 0.5, y0 + Math.floor(cur / K) / 2 - 0.5]);
        const next = links.get(cur)!.find((n) => n !== prev && !seen.has(n));
        if (next === undefined) break;
        prev = cur;
        cur = next;
      }
      if (loop.length < 8) continue;
      let area = 0;
      let cx = 0;
      let cy = 0;
      for (let i = 0; i < loop.length; i++) {
        const [ax, ay] = loop[i];
        const [bx, by] = loop[(i + 1) % loop.length];
        area += ax * by - bx * ay;
        cx += ax;
        cy += ay;
      }
      cx /= loop.length;
      cy /= loop.length;
      // skip specks, and pieces of a neighbouring part that reach into the padding
      if (Math.abs(area) / 2 < MIN_AREA) continue;
      if (cx < box[0] || cx > box[2] || cy < box[1] || cy > box[3]) continue;
      loops.push({ pts: simplify(loop), area: Math.abs(area) / 2 });
    }
    const holes = loops.map((l) => loops.filter((o) => o !== l && inside(l.pts[0], o.pts)).length % 2 === 1);
    const biggest = Math.max(0, ...loops.filter((_, i) => !holes[i]).map((l) => l.area));
    const keep = loops.filter((l, i) => !holes[i] || l.area >= biggest * MIN_HOLE);
    if (keep.length) out[key] = keep.map((l) => "M" + l.pts.map(([x, y]) => `${x.toFixed(1)} ${y.toFixed(1)}`).join("L") + "Z").join("");
  }
  return out;
}

/** is point p inside the closed polygon (ray casting) */
function inside([px, py]: [number, number], poly: [number, number][]): boolean {
  let hit = false;
  for (let i = 0, j = poly.length - 1; i < poly.length; j = i++) {
    const [xi, yi] = poly[i];
    const [xj, yj] = poly[j];
    if (yi > py !== yj > py && px < ((xj - xi) * (py - yi)) / (yj - yi) + xi) hit = !hit;
  }
  return hit;
}

/** Ramer–Douglas–Peucker on a closed loop (split at the first point and the point farthest from it) */
function simplify(loop: [number, number][]): [number, number][] {
  const far = loop.reduce((best, p, i) => {
    const d = (p[0] - loop[0][0]) ** 2 + (p[1] - loop[0][1]) ** 2;
    return d > best.d ? { i, d } : best;
  }, { i: 0, d: -1 }).i;
  const a = rdp(loop.slice(0, far + 1));
  const b = rdp([...loop.slice(far), loop[0]]);
  return [...a.slice(0, -1), ...b.slice(0, -1)];
}

function rdp(pts: [number, number][]): [number, number][] {
  if (pts.length < 3) return pts;
  const [ax, ay] = pts[0];
  const [bx, by] = pts[pts.length - 1];
  const len = Math.hypot(bx - ax, by - ay) || 1;
  let max = 0;
  let at = 0;
  for (let i = 1; i < pts.length - 1; i++) {
    const d = Math.abs((bx - ax) * (ay - pts[i][1]) - (ax - pts[i][0]) * (by - ay)) / len;
    if (d > max) {
      max = d;
      at = i;
    }
  }
  if (max <= SIMPLIFY) return [pts[0], pts[pts.length - 1]];
  return [...rdp(pts.slice(0, at + 1)).slice(0, -1), ...rdp(pts.slice(at))];
}
