"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { ReactNode } from "react";
import type { ShowPart } from "@/lib/showcase";
import PartCard, { usePartPrices } from "./PartCard";
import s from "./exploded.module.css";
import { traceOutlines } from "./traceOutline";
import { useScrollProgress } from "./useScrollProgress";

/*
 * The new PC taking itself apart as you scroll, at the top of the home page.
 * Blender renders one H.264 video per layout (<dir>/{desktop,phone}.mp4, 480 frames at 60 fps, a keyframe
 * every 5 frames so seeking is quick). Scrolling sets the video's time, like Apple's product pages.
 * When the last frame is reached the parts become clickable, using the outlines the render script saved
 * (<dir>/hotspots_*.json, in frame pixels), and `end` (the Buy row) slides in.
 */

const FRAMES = 480; // must match the render (hotspots_*.json "frame")
const FPS = 60;
const END = 0.8; // scroll progress at which the last frame shows; the rest of the section holds it

type Spot = { label: string; box: [number, number, number, number]; hull: [number, number][] };
type Spots = { size: [number, number]; parts: Record<string, Spot> };
type Layout = "desktop" | "phone";

type Props = {
  dir: string; // public folder with {desktop,phone}.mp4, poster_*.webp, hotspots_*.json and parts/<key>.webp
  parts: ShowPart[];
  title: ReactNode;
  sub: ReactNode;
  end: ReactNode; // shown once the parts are spread out
};

export default function ExplodedBuild({ dir, parts, title, sub, end }: Props) {
  const section = useRef<HTMLElement>(null);
  const prices = usePartPrices(parts);
  const [layout, setLayout] = useState<Layout | null>(null);
  const [spots, setSpots] = useState<Record<Layout, Spots> | null>(null);
  const [done, setDone] = useState(false);
  const [hover, setHover] = useState<string | null>(null);
  const [open, setOpen] = useState<{ key: string; from: DOMRect | null } | null>(null);
  // the video's last frame, drawn once so each part's exact edge can be traced for the hover highlight
  const [lastFrame, setLastFrame] = useState<{ layout: Layout; ctx: CanvasRenderingContext2D } | null>(null);

  const video = useRef<HTMLVideoElement>(null);
  // The frame follows the scroll position directly, with no easing (the user tried both; direct felt less laggy).
  const pos = useRef(0); // frame the scroll position asks for
  const pending = useRef<number | null>(null); // time to seek to once the current seek finishes

  // portrait screens get the tall render
  useEffect(() => {
    const pick = () => setLayout(window.innerWidth / window.innerHeight < 0.8 ? "phone" : "desktop");
    pick();
    window.addEventListener("resize", pick);
    return () => window.removeEventListener("resize", pick);
  }, []);

  useEffect(() => {
    Promise.all((["desktop", "phone"] as const).map((l) => fetch(`${dir}/hotspots_${l}.json`).then((r) => r.json() as Promise<Spots>)))
      .then(([desktop, phone]) => setSpots({ desktop, phone }))
      .catch(() => {});
  }, [dir]);

  // shows frame `at`. One seek at a time: asking again mid-seek makes the browser drop the first one, so a fast
  // scroll would show nothing until it stopped. Instead the newest request waits and runs when the seek lands.
  const show = useCallback((at: number) => {
    const v = video.current;
    if (!v || v.readyState < 1) return;
    const t = (Math.min(FRAMES - 1, Math.max(0, Math.round(at))) + 0.5) / FPS; // middle of the frame, never on an edge
    if (v.seeking) {
      pending.current = t;
      return;
    }
    if (Math.abs(v.currentTime - t) > 0.001) v.currentTime = t;
  }, []);

  // download the whole video first (a blob seeks instantly anywhere; streaming would stall on unbuffered parts)
  useEffect(() => {
    const v = video.current;
    if (!layout || !v) return;
    let url = "";
    let stopped = false;
    let probe: HTMLVideoElement | null = null;
    const ctl = new AbortController();
    const onSeeked = () => {
      const t = pending.current;
      pending.current = null;
      if (t != null && Math.abs(v.currentTime - t) > 0.001) v.currentTime = t;
    };
    const onReady = () => {
      // iOS Safari only paints a paused video's frames after it has played once
      v.play().then(() => { v.pause(); show(pos.current); }, () => show(pos.current));
      show(pos.current);
    };
    v.muted = true;
    v.addEventListener("seeked", onSeeked);
    // Safari can stop at metadata without firing loadeddata, so either event starts it
    v.addEventListener("loadedmetadata", onReady, { once: true });
    v.addEventListener("loadeddata", onReady, { once: true });
    fetch(`${dir}/${layout}.mp4`, { signal: ctl.signal })
      .then((r) => r.blob())
      .then((b) => {
        if (stopped) return;
        url = URL.createObjectURL(b);
        v.src = url;
        v.load(); // Safari won't load a src set from script until asked
        // a second, hidden player jumps to the last frame and copies it, without touching the one on screen
        probe = document.createElement("video");
        probe.muted = true;
        probe.playsInline = true;
        probe.preload = "auto";
        const pr = probe;
        pr.addEventListener("loadeddata", () => (pr.currentTime = (FRAMES - 0.5) / FPS), { once: true });
        pr.addEventListener(
          "seeked",
          () => {
            const c = document.createElement("canvas");
            c.width = pr.videoWidth;
            c.height = pr.videoHeight;
            const ctx = c.getContext("2d", { willReadFrequently: true });
            if (!ctx || stopped) return;
            ctx.drawImage(pr, 0, 0);
            setLastFrame({ layout, ctx });
            pr.removeAttribute("src");
            pr.load();
          },
          { once: true },
        );
        pr.src = url;
        pr.load();
      })
      .catch(() => {});
    return () => {
      stopped = true;
      ctl.abort();
      v.removeEventListener("seeked", onSeeked);
      v.removeEventListener("loadedmetadata", onReady);
      v.removeEventListener("loadeddata", onReady);
      v.removeAttribute("src");
      v.load();
      probe?.removeAttribute("src");
      if (url) URL.revokeObjectURL(url);
    };
  }, [layout, show, dir]);

  useScrollProgress(
    section,
    useCallback(
      (p: number) => {
        pos.current = Math.min(1, p / END) * (FRAMES - 1);
        show(pos.current);
        setDone(pos.current >= FRAMES - 1.5);
      },
      [show],
    ),
  );

  const sp = layout && spots ? spots[layout] : null;
  const [W, H] = sp?.size ?? (layout === "phone" ? [1080, 1920] : [1920, 1080]);
  // small parts on top so they win the click where outlines touch
  const order = useMemo(() => {
    if (!sp) return [];
    const area = (b: Spot["box"]) => (b[2] - b[0]) * (b[3] - b[1]);
    return parts.filter((p) => sp.parts[p.key]).sort((a, b) => area(sp.parts[b.key].box) - area(sp.parts[a.key].box));
  }, [sp, parts]);

  // exact silhouettes; a part without one (e.g. the frame couldn't be read) falls back to the rough outline
  const edges = useMemo(() => {
    if (!sp || !lastFrame || lastFrame.layout !== layout) return {} as Record<string, string>;
    return traceOutlines(lastFrame.ctx, sp.size, Object.fromEntries(Object.entries(sp.parts).map(([k, p]) => [k, p.box])));
  }, [sp, lastFrame, layout]);

  const openPart = (p: ShowPart, el: Element | null) => setOpen({ key: p.key, from: el?.getBoundingClientRect() ?? null });

  return (
    <section ref={section} className={s.scene} data-done={done}>
      <div className={s.stage}>
        <div className={s.intro}>
          <h1>{title}</h1>
          <p className={s.sub}>{sub}</p>
        </div>

        <div className={s.frameBox} style={{ aspectRatio: `${W} / ${H}`, width: `min(100%, calc((100svh - 52px) * ${W / H}))` }}>
          <video
            ref={video}
            className={s.canvas}
            poster={layout ? `${dir}/poster_${layout}.webp` : undefined}
            muted
            playsInline
            preload="auto"
            disablePictureInPicture
            disableRemotePlayback
            aria-hidden="true"
            tabIndex={-1}
          />
          {sp && (
            <svg className={s.spots} viewBox={`0 0 ${W} ${H}`} aria-hidden={!done}>
              {order.map((p) =>
                edges[p.key] ? <path key={`e-${p.key}`} d={edges[p.key]} className={s.edge} data-hover={hover === p.key} fillRule="evenodd" /> : null,
              )}
              {order.map((p) => (
                <polygon
                  key={p.key}
                  points={sp.parts[p.key].hull.map((pt) => pt.join(",")).join(" ")}
                  className={s.spot}
                  data-hover={hover === p.key}
                  data-rough={!edges[p.key]}
                  tabIndex={done ? 0 : -1}
                  role="button"
                  aria-label={`${p.role}: ${p.name}`}
                  onMouseEnter={() => setHover(p.key)}
                  onMouseLeave={() => setHover(null)}
                  onFocus={() => setHover(p.key)}
                  onBlur={() => setHover(null)}
                  onClick={(e) => openPart(p, e.currentTarget)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      openPart(p, e.currentTarget);
                    }
                  }}
                />
              ))}
            </svg>
          )}
          {sp && hover && sp.parts[hover] && (
            <div
              className={s.tip}
              style={{ left: `${((sp.parts[hover].box[0] + sp.parts[hover].box[2]) / 2 / W) * 100}%`, top: `${(sp.parts[hover].box[1] / H) * 100}%` }}
            >
              {parts.find((p) => p.key === hover)?.role}
            </div>
          )}
        </div>
        <div className={s.end}>{end}</div>
      </div>

      {open && (
        <PartCard
          parts={parts}
          dir={dir}
          current={open.key}
          prices={prices}
          from={open.from}
          onChange={(key) => setOpen({ key, from: null })}
          onClose={() => setOpen(null)}
        />
      )}
    </section>
  );
}
