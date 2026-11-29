// The Team5 logo: a rounded tile in the store's gradient with a drawn "5", then the wordmark.
// The same tile is the site icon (app/icon.svg).

import { DEFAULT_STORE_NAME } from "@/lib/brand";

export function LogoMark({ size = 26 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true" style={{ flex: "none", display: "block" }}>
      <defs>
        <linearGradient id="team5-g" x1="0" y1="32" x2="32" y2="0" gradientUnits="userSpaceOnUse">
          <stop offset="0" stopColor="#6e3bff" />
          <stop offset="0.55" stopColor="#ff2d87" />
          <stop offset="1" stopColor="#f5a623" />
        </linearGradient>
      </defs>
      <rect width="32" height="32" rx="8" fill="url(#team5-g)" />
      <path
        d="M21 8.5H12.6L11.6 15.2C12.9 14.2 14.4 13.7 16 13.7C19.3 13.7 21.6 15.9 21.6 19C21.6 22.1 19.2 24.2 16 24.2C13.8 24.2 12 23.2 10.9 21.5"
        fill="none" stroke="#fff" strokeWidth="3.2" strokeLinecap="round" strokeLinejoin="round"
      />
    </svg>
  );
}

export default function Logo({ name }: { name: string }) {
  const team5 = name === DEFAULT_STORE_NAME;
  return (
    <span style={{ display: "inline-flex", alignItems: "center", gap: 8 }}>
      <LogoMark />
      {team5 ? (
        <span style={{ fontWeight: 800, letterSpacing: "-0.03em", fontSize: 18 }}>
          Team<span style={{ color: "#ff2d87" }}>5</span>
        </span>
      ) : (
        name
      )}
    </span>
  );
}
