"use client";

import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { api, money } from "@/lib/api";
import type { ShowPart } from "@/lib/showcase";
import s from "./partcard.module.css";

export type PartPrice = { id: number; retailer: string; price_cents: number; url: string };

/** Today's single lowest in-stock price per part (by part key), from the price tracker. */
export function usePartPrices(parts: ShowPart[]) {
  const [prices, setPrices] = useState<Record<string, PartPrice> | null>(null);
  useEffect(() => {
    const ids = parts.flatMap((p) => (p.trackerId ? [p.trackerId] : []));
    if (!ids.length) return;
    api
      .get<{ prices: PartPrice[] }>(`/api/parts/prices?ids=${ids.join(",")}`)
      .then(({ prices: list }) => {
        const out: Record<string, PartPrice> = {};
        for (const part of parts) {
          const hit = list.find((x) => x.id === part.trackerId);
          if (hit) out[part.key] = hit;
        }
        setPrices(out);
      })
      .catch(() => setPrices({}));
  }, [parts]);
  return prices;
}

type Props = {
  parts: ShowPart[];
  dir: string; // the build's public folder; part pictures are in <dir>/parts
  current: string;
  prices: Record<string, PartPrice> | null; // null while loading
  from: DOMRect | null; // where the clicked part is on screen: the card flies out of it
  onChange: (key: string) => void;
  onClose: () => void;
};

/**
 * A card in the middle of the screen. It starts on the picture side, at the size and place of the part that was
 * clicked, then flies to the centre while flipping over to the details side. The picture side is only seen in flight.
 */
export default function PartCard({ parts, dir, current, prices, from, onChange, onClose }: Props) {
  const idx = Math.max(0, parts.findIndex((p) => p.key === current));
  const part = parts[idx];
  const price = prices?.[part.key];

  const [angle, setAngle] = useState(180); // 0, 360, ... = details; 180, 540, ... = picture
  const [placed, setPlaced] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const place = useRef<HTMLDivElement>(null);
  const closeBtn = useRef<HTMLButtonElement>(null);

  // start where the part is, then fly to the middle and flip to the details
  const [start] = useState(() => {
    if (!from || typeof window === "undefined") return "scale(0.85)";
    const w = Math.min(400, window.innerWidth - 32);
    const dx = from.left + from.width / 2 - window.innerWidth / 2;
    const dy = from.top + from.height / 2 - (window.innerHeight + 52) / 2;
    const k = Math.min(1, Math.max(0.12, Math.max(from.width, from.height) / w));
    return `translate(${dx}px, ${dy}px) scale(${k})`;
  });
  useLayoutEffect(() => {
    place.current?.getBoundingClientRect(); // commit the start position before animating away from it
    const id = requestAnimationFrame(() => {
      setPlaced(true);
      setAngle(0);
    });
    return () => cancelAnimationFrame(id);
  }, []);

  const close = () => {
    setLeaving(true);
    setTimeout(onClose, 260);
  };
  const go = (d: number) => {
    onChange(parts[(idx + d + parts.length) % parts.length].key);
    setAngle((a) => Math.round(a / 360) * 360 + d * 360); // a full turn, landing on the details side
  };

  useEffect(() => {
    closeBtn.current?.focus({ preventScroll: true });
    const html = document.documentElement;
    const prev = html.style.overflow;
    html.style.overflow = "hidden";
    return () => {
      html.style.overflow = prev;
    };
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") close();
      else if (e.key === "ArrowRight") go(1);
      else if (e.key === "ArrowLeft") go(-1);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const showingDetails = (((angle % 360) + 360) % 360) === 0;

  return (
    <div className={s.backdrop} data-in={placed && !leaving} onClick={close}>
      <div
        ref={place}
        className={s.place}
        data-placed={placed}
        data-leaving={leaving}
        style={{ transform: placed ? undefined : start }}
        role="dialog"
        aria-modal="true"
        aria-labelledby="flip-title"
        onClick={(e) => e.stopPropagation()}
      >
        <div className={s.card} style={{ transform: `rotateY(${angle}deg)` }}>
          {/* details side */}
          <div className={`${s.face} ${s.details}`} aria-hidden={!showingDetails}>
            <span className={s.kicker}>{part.role}</span>
            <h2 id="flip-title">{part.name}</h2>
            <div className={s.specs}>
              {part.specs.map((x) => (
                <span key={x}>{x}</span>
              ))}
            </div>
            <p className={s.why}>{part.why}</p>

            <div className={s.price}>
              {part.priceNote ? (
                <span className={s.label}>{part.priceNote}</span>
              ) : price ? (
                <>
                  <div>
                    <div className={s.label}>Lowest today</div>
                    <div className={s.big}>{money(price.price_cents)}</div>
                  </div>
                  <a className={s.store} href={price.url} target="_blank" rel="noopener noreferrer nofollow" tabIndex={showingDetails ? 0 : -1}>
                    {price.retailer} ↗
                  </a>
                </>
              ) : prices ? (
                <span className={s.label}>Not in stock at the stores we check today.</span>
              ) : null}
            </div>
          </div>

          {/* picture side */}
          <div className={`${s.face} ${s.picture}`} aria-hidden={showingDetails}>
            {/* eslint-disable-next-line @next/next/no-img-element -- static render from public/, sized by the card's CSS */}
            <img src={`${dir}/parts/${part.key}.webp`} alt={part.name} />
            <div className={s.caption}>
              <span className={s.kicker}>{part.role}</span>
              <b>{part.name}</b>
            </div>
          </div>
        </div>

        <div className={s.nav}>
          <button className={s.navBtn} onClick={() => go(-1)} aria-label="Previous part">‹</button>
          <span className={s.count}>{idx + 1} / {parts.length}</span>
          <button className={s.navBtn} onClick={() => go(1)} aria-label="Next part">›</button>
        </div>
        <button ref={closeBtn} className={s.close} onClick={close} aria-label="Close">×</button>
      </div>
    </div>
  );
}
