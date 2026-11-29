"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { Suspense, useEffect, useRef, useState } from "react";
import AddressForm from "@/components/AddressForm";
import { PageLoading } from "@/components/Loading";
import { api, availabilityText, money, type Product, type ShipTo } from "@/lib/api";
import { BUY_SECTIONS, OVERVIEW_IMAGE, type BuySection } from "@/lib/buy-config";
import { useMe } from "@/lib/me";
import s from "./buy.module.css";

// Apple-style buy page: the choices on the right, one section each; the picture on the left follows the section
// you're looking at. Nothing is chosen at first: the customer picks in every section (even when there's only one
// option) before Continue opens the address form. Every option is included in the price for now.

const CATEGORY_TITLE: Record<string, string> = {
  cpu: "Processor", gpu: "Graphics", ram: "Memory", storage: "Storage", motherboard: "Motherboard",
  psu: "Power supply", case: "Case", cooler: "Cooling", other: "Other",
};

// Products without a buy-page setup get one section per part from their parts list.
function sectionsFor(p: Product): BuySection[] {
  const cfg = BUY_SECTIONS[p.slug];
  if (cfg) return cfg;
  const img = p.photos?.[0] ?? OVERVIEW_IMAGE;
  return (p.specs ?? []).map((x) => ({
    key: x.category,
    title: CATEGORY_TITLE[x.category] ?? x.category,
    question: "",
    image: img,
    imageAlt: p.name,
    options: [{ name: x.qty > 1 ? `${x.qty} × ${x.name}` : x.name, detail: "" }],
  }));
}

function Inner() {
  const { slug } = useParams<{ slug: string }>();
  const { user } = useMe();
  const router = useRouter();
  const [p, setP] = useState<Product | null>(null);
  const [error, setError] = useState("");
  const [ordering, setOrdering] = useState(false);
  const [active, setActive] = useState<string | null>(null);
  const [picked, setPicked] = useState<Record<string, string>>({}); // section key -> option name
  const refs = useRef<Record<string, HTMLElement | null>>({});

  useEffect(() => {
    api.get<Product>(`/api/products/${slug}`).then(setP).catch((e: Error) => setError(e.message));
  }, [slug]);

  // The picture follows the section under a line a third of the way down the screen. At the very top of the page,
  // and above the first section, it shows the whole PC; past the last section it keeps the last one.
  useEffect(() => {
    if (!p) return;
    const els = Object.values(refs.current).filter(Boolean) as HTMLElement[];
    let frame = 0;
    const pick = () => {
      frame = 0;
      if (window.scrollY < 60 || !els.length) return setActive(null);
      const line = window.innerHeight / 3;
      let key: string | null = null;
      for (const el of els) if (el.getBoundingClientRect().top <= line) key = el.getAttribute("data-key");
      setActive(key);
    };
    const onScroll = () => { if (!frame) frame = requestAnimationFrame(pick); };
    window.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", onScroll);
    onScroll();
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("scroll", onScroll);
      window.removeEventListener("resize", onScroll);
    };
  }, [p]);

  if (error) return <div className="page narrow"><div className="error">{error}</div><Link href="/spark">Back to the Spark</Link></div>;
  if (!p) return <PageLoading />;

  const sections = sectionsFor(p);
  const order = async (ship: ShipTo) => {
    const r = await api.post<{ id: number }>(`/api/products/${p.slug}/order`, ship);
    router.push(`/account/shop-orders/${r.id}`);
  };
  const shown = sections.find((x) => x.key === active);
  const allPicked = sections.every((x) => picked[x.key]);
  const pictures = [{ key: "", src: OVERVIEW_IMAGE, alt: p.name }, ...sections.map((x) => ({ key: x.key, src: x.image, alt: x.imageAlt }))];

  return (
    <div className="page">
      <div className={s.wrap}>
        <div className={s.stage}>
          {pictures.map((pic) => (
            // eslint-disable-next-line @next/next/no-img-element
            <img key={pic.key || "overview"} src={pic.src} alt={pic.alt}
              data-on={(shown?.key ?? "") === pic.key} />
          ))}
        </div>

        <div>
          <div className={s.head}>
            <h1>Buy {p.name}</h1>
            <p className="mute">{p.tagline}</p>
            <p className={s.from}><b>{money(p.price_cents)}</b></p>
          </div>

          {sections.map((sec) => (
            <section key={sec.key} data-key={sec.key} ref={(el) => { refs.current[sec.key] = el; }} className={s.section}>
              <h2>{sec.title}.{sec.question && <> <span>{sec.question}</span></>}</h2>
              {sec.options.map((o) => (
                <button type="button" key={o.name} className={`choice ${s.option}`} aria-pressed={picked[sec.key] === o.name}
                  onClick={() => setPicked((x) => {
                    // clicking the chosen option again clears the choice
                    const next = { ...x };
                    if (next[sec.key] === o.name) delete next[sec.key];
                    else next[sec.key] = o.name;
                    return next;
                  })}>
                  <span>
                    <b>{o.name}</b>
                    {o.detail && <small>{o.detail}</small>}
                  </span>
                  <span className={s.included}>Included</span>
                </button>
              ))}
            </section>
          ))}

          <div className={s.summary}>
            <h2>Your {p.name}</h2>
            <ul>
              {sections.map((sec) => {
                const o = sec.options.find((x) => x.name === picked[sec.key]);
                return o
                  ? <li key={sec.key}>{o.name}{o.detail ? `, ${o.detail}` : ""}</li>
                  : <li key={sec.key} className={s.todo}>Choose your {sec.title.toLowerCase()}</li>;
              })}
            </ul>
            <div className={s.total}><span>Total</span><b>{money(p.price_cents)}</b></div>
            <p className="mute small" style={{ margin: 0 }}>{availabilityText(p)} · {p.warranty_months}-month warranty</p>
            {ordering ? (
              user ? (
                <div style={{ marginTop: 18 }}><AddressForm onSubmit={order} onCancel={() => setOrdering(false)} /></div>
              ) : <p style={{ marginTop: 18 }}><Link href={`/login?next=/new/${p.slug}`}>Log in</Link> to order.</p>
            ) : (
              <>
                <button className={s.buy} onClick={() => setOrdering(true)} disabled={!allPicked}>Continue</button>
                {!allPicked && <p className="mute small" style={{ margin: "10px 0 0", textAlign: "center" }}>Make a choice in each section to continue.</p>}
              </>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

export default function ProductPage() {
  return <Suspense fallback={<PageLoading />}><Inner /></Suspense>;
}
