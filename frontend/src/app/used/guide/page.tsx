"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { api, type PublicSettings } from "@/lib/api";

// Seller guide: what happens, step by step, from applying to getting paid. "Start" leads to the sell form.
// DRAFT: the packing advice and timings are placeholders to confirm.

export default function SellerGuide() {
  const [st, setSt] = useState<PublicSettings | null>(null);
  useEffect(() => {
    api.get<PublicSettings>("/api/settings/public").then(setSt).catch(() => {});
  }, []);

  return (
    <div className="page narrow stack">
      <h1>I want to sell</h1>
      <p className="mute">You send us your PC. We test it, price it, list it and ship it to the buyer. Here&apos;s how it works.</p>

      <section className="card">
        <h2>1. Tell us about your PC</h2>
        <p>Fill in a short form: what&apos;s inside, how old it is, and anything wrong with it. Add photos of:</p>
        <ul>
          <li>the <b>front</b> and the <b>side panel</b>, in good light</li>
          <li>the <b>inside</b>, with the side panel off</li>
          <li>the <b>ports</b> on the back</li>
        </ul>
      </section>

      <section className="card">
        <h2>2. Wait for our OK</h2>
        <p>We check that it&apos;s a PC we can sell, usually within a couple of days. Please don&apos;t ship anything before we accept it: we can&apos;t take PCs we haven&apos;t approved.</p>
      </section>

      <section className="card">
        <h2>3. Pack it and send it to us</h2>
        <p>Once we accept it, your account shows our address and how to send it (drop off or ship).</p>
        <ul>
          <li>Take out the graphics card if it&apos;s big, wrap it in an anti-static bag and pack it separately in the same box.</li>
          <li>Fill the inside of the case with packing foam or air bags so nothing can move.</li>
          <li>Use a strong box with at least 5 cm of padding on every side.</li>
          <li>Put a note with your account email in the box.</li>
          <li>Sign out of your accounts and back up your files. We wipe the drives before listing.</li>
        </ul>
      </section>

      <section className="card">
        <h2>4. We test it and propose a price</h2>
        <p>We test every part and grade the condition. Then we propose a price. You can accept it, counter once, or ask for the PC back.</p>
      </section>

      <section className="card">
        <h2>5. It sells, you get paid</h2>
        <p>
          We list it and ship it to the buyer.
          {st && <> The buyer has {st.used_guarantee_days} days to return it if it isn&apos;t as described; after that we pay you the price minus our {st.fee_percent}% fee.</>}
        </p>
      </section>

      <Link href="/used/sell" className="btn big">Start</Link>
    </div>
  );
}
