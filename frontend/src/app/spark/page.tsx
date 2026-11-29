"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type ReactNode } from "react";
import SparkNav from "@/components/spark/SparkNav";
import Airflow from "@/components/spark/Airflow";
import RearPanel, { type PortGroup } from "@/components/spark/RearPanel";
import { useInView } from "@/components/spark/useInView";
import { api, type Product } from "@/lib/api";
import { LOAD, PERFORMANCE, POWER, STEEL_NOMAD_AVG, TEMPS, TESTS, type Resolution } from "@/lib/spark";
import s from "./spark.module.css";

// "Learn more" for the Spark: performance, cooling and testing, setting it up, and where to get help.

const SLUG = "spark";

function Sample() {
  return <span className={s.sample} title="Placeholder until our own bench tests are done">Sample figures</span>;
}

/** A number that glides to its new value instead of jumping. */
function Count({ to }: { to: number }) {
  const [shown, setShown] = useState(to);
  const from = useRef(to);
  useEffect(() => {
    const start = performance.now();
    const a = from.current;
    let id = 0;
    const tick = (now: number) => {
      const k = Math.min(1, (now - start) / 700);
      const v = Math.round(a + (to - a) * (1 - Math.pow(1 - k, 3)));
      from.current = v;
      setShown(v);
      if (k < 1) id = requestAnimationFrame(tick);
    };
    id = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(id);
  }, [to]);
  return <>{shown}</>;
}

function Performance() {
  const [res, setRes] = useState<Resolution>("1080p");
  const [frameGen, setFrameGen] = useState(true);
  const [ref, seen] = useInView<HTMLDivElement>();
  const view = PERFORMANCE[res];
  // one scale for both resolutions, so switching shows the drop honestly
  const max = Math.max(...Object.values(PERFORMANCE).flatMap((v) => v.games.map((g) => g.frameGen)));
  return (
    <section id="performance" className={s.section}>
      <p className={s.eyebrow}>Performance</p>
      <h2 className={s.h2}>Today&apos;s biggest games.<br /><span key={res} className={s.fade}>{view.headline}</span></h2>
      <p key={res} className={`${s.lead} ${s.fade}`}>{view.lead}</p>

      <div className={s.toggleRow}>
        <div className={s.segment} role="radiogroup" aria-label="Resolution">
          {(Object.keys(PERFORMANCE) as Resolution[]).map((r) => (
            <button key={r} role="radio" aria-checked={res === r} onClick={() => setRes(r)}>
              {PERFORMANCE[r].label}
            </button>
          ))}
        </div>
        <button className={s.toggle} role="switch" aria-checked={frameGen} aria-label="DLSS 4 Frame Generation" onClick={() => setFrameGen((v) => !v)}>
          <span className={s.knob} />
        </button>
        <span>DLSS 4 Frame Generation</span>
        <Sample />
      </div>

      <div ref={ref} className={s.chart} data-seen={seen}>
        {view.games.map((g, i) => {
          const fps = frameGen ? g.frameGen : g.native;
          return (
            <div key={g.game} className={s.row} style={{ transitionDelay: `${i * 80}ms` }}>
              <div className={s.game}>
                <b>{g.game}</b>
                <span key={res} className={s.fade}>{g.settings}</span>
              </div>
              <div className={s.barTrack}>
                <div className={s.bar} style={{ width: seen ? `${(fps / max) * 100}%` : "0%" }} />
                <span className={s.fps}><Count to={fps} /> <small>fps</small></span>
              </div>
            </div>
          );
        })}
      </div>
      <p className={s.foot}>Average frames per second at <span key={res} className={s.fade}>{view.pixels}</span>. Fortnite doesn&apos;t offer Frame Generation.</p>
    </section>
  );
}

function Meter({ label, value, note, play }: { label: string; value: number; note: string; play: boolean }) {
  return (
    <div className={s.meter}>
      <div className={s.meterHead}><b>{label}</b><span className={s.meterNum}>{value}%</span></div>
      <div className={s.meterTrack}><div className={s.meterFill} style={{ width: play ? `${value}%` : "0%" }} /></div>
      <p>{note}</p>
    </div>
  );
}

function Cooling() {
  const [airRef, airSeen] = useInView<HTMLDivElement>(0.4);
  const [loadRef, loadSeen] = useInView<HTMLDivElement>(0.4);
  return (
    <section id="cooling" className={s.section}>
      <p className={s.eyebrow}>Cooling and balance</p>
      <h2 className={s.h2}>Cool air in.<br />Heat straight out the back.</h2>
      <p className={s.lead}>
        Fresh air comes in through the bottom, top and front. The graphics card and the processor cooler push their warm air straight out the back, so the parts never breathe their own heat.
      </p>
      <div ref={airRef} className={s.figure}><Airflow play={airSeen} /></div>

      <div className={s.split}>
        <div>
          <h3 className={s.h3}>Every part pulls its weight.</h3>
          <p className={s.body}>
            We matched the processor to the graphics card so neither waits on the other. In games the graphics card runs flat out, which is what you want. The processor keeps up with room to spare, so there&apos;s no bottleneck holding the frame rate back.
          </p>
          <Sample />
        </div>
        <div ref={loadRef} className={s.meters}>
          <Meter label="Graphics card" value={LOAD.gpu} note="Fully used: every frame it can make, you see." play={loadSeen} />
          <Meter label="Processor" value={LOAD.cpu} note="Headroom left for Discord, music and the browser." play={loadSeen} />
        </div>
      </div>

      <div className={s.tiles}>
        <div className={s.tile}><span className={s.big}>{TEMPS.cpu}°C</span><span>Hottest the processor got in a 1-hour stress test</span></div>
        <div className={s.tile}><span className={s.big}>{TEMPS.gpu}°C</span><span>Hottest the graphics card got in the same test</span></div>
      </div>
    </section>
  );
}

function Testing() {
  return (
    <section id="testing" className={s.section}>
      <p className={s.eyebrow}>Tested before it ships</p>
      <h2 className={s.h2}>Every Spark is<br />pushed to its limit first.</h2>
      <p className={s.lead}>
        Before your Spark leaves us, it runs benchmarks and stress tests for hours. If any number is off, it doesn&apos;t ship. <Sample />
      </p>

      <div className={s.tests}>
        {TESTS.map((t) => (
          <div key={t.name} className={s.test}>
            <span className={s.testName}>{t.name}</span>
            <span className={s.testResult}>{t.result}</span>
            <span className={s.testWhat}>{t.what}</span>
          </div>
        ))}
      </div>
      <p className={s.foot}>For comparison, UL&apos;s average Steel Nomad score for an RTX 5060 is {STEEL_NOMAD_AVG.toLocaleString("en-CA")}.</p>

      <h3 className={s.h3c}>How much power it draws.</h3>
      <div className={s.tiles3}>
        <div className={s.tile}><span className={s.big}>{POWER.idle} W</span><span>On the desktop</span></div>
        <div className={s.tile}><span className={s.big}>{POWER.gaming} W</span><span>Playing a game</span></div>
        <div className={s.tile}><span className={s.big}>{POWER.max} W</span><span>Stress test, everything at 100%</span></div>
      </div>
      <p className={s.foot}>
        Measured at the wall. The {POWER.psu} W power supply is never more than about {Math.round((POWER.max / POWER.psu) * 100)}% loaded, so it stays quiet and has room for a bigger graphics card later.
      </p>
    </section>
  );
}

const STEPS: { title: string; body: ReactNode; port: PortGroup }[] = [
  {
    title: "Plug your monitor into the graphics card",
    body: (
      <>
        Use one of the ports on the <b>graphics card</b>: any of the three DisplayPorts or the HDMI. The motherboard&apos;s own HDMI and DisplayPort stay dark, because the Spark&apos;s processor has no built-in graphics.
      </>
    ),
    port: "gpu",
  },
  {
    title: "Not these two",
    body: <>The motherboard&apos;s HDMI and DisplayPort won&apos;t show a picture with this processor. If your screen stays black, check the cable is in the graphics card.</>,
    port: "boardVideo",
  },
  {
    title: "Wireless receiver in a black USB 2.0 port",
    body: (
      <>
        Put the little receiver for a wireless mouse, keyboard or headset in one of the two <b>black USB 2.0</b> ports, the pair above the purple-and-green round port. USB 3 ports can interfere with 2.4 GHz receivers and make the mouse stutter.
      </>
    ),
    port: "usb2",
  },
  {
    title: "Wired gear in the blue ports",
    body: <>Wired keyboards, mice, controllers and USB drives go in the blue USB 3.2 ports or the USB-C port. There are more USB ports on the front of the case.</>,
    port: "usb3",
  },
  {
    title: "Internet: use a network cable",
    body: <>Plug a network cable from your router into the LAN port (2.5 Gb/s). The Spark has no Wi-Fi built in; a USB Wi-Fi adapter works if a cable can&apos;t reach.</>,
    port: "lan",
  },
  {
    title: "Speakers and mic",
    body: <>Speakers or headphones go in the green jack, a microphone in the pink one. The blue one is line in. USB and Bluetooth headsets just need a USB port.</>,
    port: "audio",
  },
];

function Setup() {
  const [step, setStep] = useState(0);
  return (
    <section id="setup" className={s.section}>
      <p className={s.eyebrow}>Setting it up</p>
      <h2 className={s.h2}>Out of the box<br />and playing in minutes.</h2>

      <div className={s.setup}>
        <ol className={s.steps}>
          {STEPS.map((st, i) => (
            <li key={st.title} data-on={i === step}>
              <button onClick={() => setStep(i)} aria-expanded={i === step}>
                <span className={s.stepNo}>{i + 1}</span>
                <span>{st.title}</span>
              </button>
              {i === step && <p>{st.body}</p>}
            </li>
          ))}
        </ol>
        <div className={s.panel}>
          <RearPanel on={STEPS[step].port} />
          <p className={s.foot}>The ports on the back of the Spark.</p>
        </div>
      </div>

      <h3 className={s.h3c}>Then, on the screen.</h3>
      <div className={s.cards}>
        <div className={s.card}>
          <b>Windows 11</b>
          <p>Choose your country and keyboard, connect to the internet and sign in. Setup takes about 10 minutes.</p>
        </div>
        <div className={s.card}>
          <b>Turn on the full refresh rate</b>
          <p>Settings › System › Display › Advanced display, then pick the highest refresh rate your monitor offers. Windows often starts at 60 Hz.</p>
        </div>
        <div className={s.card}>
          <b>Keep the graphics driver current</b>
          <p>Open the NVIDIA app and install updates when it asks. New drivers often make new games run faster.</p>
        </div>
        <div className={s.card}>
          <b>Run Windows Update</b>
          <p>Settings › Windows Update › Check for updates, and restart once it&apos;s done.</p>
        </div>
      </div>
    </section>
  );
}

export default function SparkPage() {
  const [p, setP] = useState<Product | null>(null);
  useEffect(() => {
    api.get<Product>(`/api/products/${SLUG}`).then(setP).catch(() => {});
  }, []);

  return (
    <div className={s.page}>
      <SparkNav name={p?.name ?? "Spark"} slug={SLUG} page="overview" />

      <header className={s.hero}>
        <p className={s.eyebrow}>{p?.name ?? "Spark"}</p>
        <h1 className={s.h1}>Built to play.</h1>
        <p className={s.lead}>{p?.tagline}</p>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img className={s.heroImg} src="/spark/side.jpg" alt="The Spark with its side panel off: processor cooler, memory, graphics card and power supply inside" />
      </header>

      <Performance />
      <Cooling />
      <Testing />
      <Setup />

      <section id="help" className={`${s.section} ${s.help}`}>
        <h2 className={s.h2}>Need help?</h2>
        <p className={s.lead}>Ask in our support forum. Our team and other owners answer there.</p>
        <div className={s.helpLinks}>
          <Link href="/support" className={s.helpCard}>
            <b>Support forum ›</b>
            <span>Browse questions others have asked.</span>
          </Link>
          <Link href="/support/new" className={s.helpCard}>
            <b>Ask a question ›</b>
            <span>Start a new thread about your Spark.</span>
          </Link>
        </div>
      </section>
    </div>
  );
}
