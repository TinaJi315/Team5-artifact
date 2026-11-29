"use client";

import { useState } from "react";

/** Main photo plus a row of small thumbnails that switch it. */
export default function PhotoGallery({ photos }: { photos: string[] }) {
  const [cur, setCur] = useState(0);
  if (!photos.length) return <div className="gallery-main gallery-empty mute">No photos</div>;
  const i = Math.min(cur, photos.length - 1);
  return (
    <div className="gallery">
      {/* eslint-disable-next-line @next/next/no-img-element -- uploaded files served by the API */}
      <img className="gallery-main" src={photos[i]} alt={`Photo ${i + 1} of ${photos.length}`} />
      {photos.length > 1 && (
        <div className="gallery-thumbs">
          {photos.map((p, n) => (
            <button key={p} type="button" aria-label={`Show photo ${n + 1}`} aria-pressed={n === i} onClick={() => setCur(n)}>
              {/* eslint-disable-next-line @next/next/no-img-element -- uploaded files served by the API */}
              <img src={p} alt="" />
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
