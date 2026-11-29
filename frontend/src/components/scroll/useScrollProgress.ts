"use client";

import { useEffect, type RefObject } from "react";

/**
 * Writes how far the user has scrolled through `ref`'s element into the CSS variable --p (0 → 1).
 * 0 = the element's top has reached the top of the viewport, 1 = its bottom has reached the bottom.
 * CSS does the rest (see exploded.module.css), so scrolling never re-renders React.
 *
 * onProgress is optional for the few things CSS can't do (counting numbers, switching a class).
 */
export function useScrollProgress(ref: RefObject<HTMLElement | null>, onProgress?: (p: number) => void) {
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      el.style.setProperty("--p", "1");
      el.dataset.static = "true";
      onProgress?.(1);
      return;
    }
    let frame = 0;
    let last = -1;
    const update = () => {
      frame = 0;
      const r = el.getBoundingClientRect();
      const travel = r.height - window.innerHeight;
      const p = travel <= 0 ? (r.top <= 0 ? 1 : 0) : Math.min(1, Math.max(0, -r.top / travel));
      if (Math.abs(p - last) < 0.0005) return;
      last = p;
      el.style.setProperty("--p", p.toFixed(4));
      onProgress?.(p);
    };
    const onScroll = () => {
      if (!frame) frame = requestAnimationFrame(update);
    };
    update();
    window.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", onScroll);
    return () => {
      window.removeEventListener("scroll", onScroll);
      window.removeEventListener("resize", onScroll);
      if (frame) cancelAnimationFrame(frame);
    };
  }, [ref, onProgress]);
}
