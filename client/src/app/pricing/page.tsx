"use client";

import Link from "next/link";
import Image from "next/image";
import { useState } from "react";
import { useAuth } from "@clerk/nextjs";

export default function PricingPage() {
  const [openFaq, setOpenFaq] = useState<number | null>(null);
  const { isSignedIn } = useAuth();

  const faqs = [
    { q: "Is InkType free right now?", a: "Yes — all templates and exports are unlocked during open beta." },
    { q: "What limits apply per upload?", a: "PDFs up to 50 pages and 50 MB." },
    { q: "What export formats are supported?", a: "Typst-compiled PDFs (Book, Academic, Minimal, Modern) and clean Markdown." },
  ];

  return (
    <main className="min-h-full w-full flex flex-col bg-background text-foreground overflow-y-auto overflow-x-hidden">
      <nav className="flex items-center justify-between px-6 py-6 md:px-12 border-b-2 border-border sticky top-0 z-50 bg-background/90 backdrop-blur">
        <Link href="/">
          <Image
            src="/InkTypeLogo-v2.png"
            alt="InkType"
            width={120}
            height={40}
            className="h-8 w-auto object-contain"
            priority
          />
        </Link>
        <Link
          href={isSignedIn ? "/app" : "/"}
          className="text-sm font-bold uppercase tracking-widest text-secondary hover:text-foreground transition-colors"
        >
          &lt;- {isSignedIn ? "Workspace" : "Back"}
        </Link>
      </nav>

      <section className="px-6 py-24 md:py-32 md:px-12 max-w-4xl mx-auto w-full">
        <div className="flex flex-col items-center mb-24 text-center">
          <h1 className="text-5xl md:text-7xl font-bold tracking-tighter mb-6 uppercase">
            Service Menu
          </h1>
          <p className="text-xl text-secondary max-w-lg leading-relaxed">
            Simple, predictable pricing. Free while in open beta.
          </p>
        </div>

        <div className="grid md:grid-cols-2 gap-0 border-2 border-foreground mb-32">
          <div className="p-12 md:border-r-2 border-border flex flex-col bg-background">
            <h2 className="text-3xl font-bold mb-2 uppercase tracking-tight">Free</h2>
            <p className="text-secondary mb-12 text-sm font-bold tracking-widest uppercase">
              Open Beta
            </p>

            <div className="text-6xl font-bold mb-12 tracking-tighter">$0</div>

            <ul className="flex flex-col gap-6 mb-12 flex-1 text-sm font-bold">
              <li className="flex justify-between border-b border-border pb-4">
                <span>Templates</span>
                <span className="text-secondary">Book, Academic, Minimal, Modern</span>
              </li>
              <li className="flex justify-between border-b border-border pb-4">
                <span>Max File Size</span>
                <span className="text-secondary">50 MB / 50 pages</span>
              </li>
              <li className="flex justify-between border-b border-border pb-4">
                <span>Export Formats</span>
                <span className="text-secondary">Typst PDF &amp; Markdown</span>
              </li>
            </ul>

            <Link
              href={isSignedIn ? "/app" : "/signin"}
              className="text-center w-full py-4 bg-foreground text-background border-2 border-foreground font-bold hover:bg-transparent hover:text-foreground transition-colors"
            >
              {isSignedIn ? "Open Workspace" : "Get Started Free"}
            </Link>
          </div>

          <div className="p-12 flex flex-col bg-sidebar">
            <h2 className="text-3xl font-bold mb-2 uppercase tracking-tight">Pro</h2>
            <p className="text-secondary mb-12 text-sm font-bold tracking-widest uppercase">
              Coming Soon
            </p>

            <div className="text-6xl font-bold mb-12 tracking-tighter">
              $10<span className="text-xl text-secondary font-bold tracking-normal">/mo</span>
            </div>

            <ul className="flex flex-col gap-6 mb-12 flex-1 text-sm font-bold">
              <li className="flex justify-between border-b border-foreground pb-4">
                <span>Hosted Workers</span>
                <span className="text-foreground">Dedicated Queue</span>
              </li>
              <li className="flex justify-between border-b border-foreground pb-4">
                <span>Document Length</span>
                <span className="text-foreground">200+ Pages</span>
              </li>
              <li className="flex justify-between border-b border-foreground pb-4">
                <span>Custom Typst Preamble</span>
                <span className="text-foreground">Included</span>
              </li>
              <li className="flex justify-between border-b border-foreground pb-4">
                <span>API Access</span>
                <span className="text-foreground">Included</span>
              </li>
            </ul>

            <Link
              href={isSignedIn ? "/checkout" : "/signin"}
              className="text-center w-full py-4 bg-background text-foreground font-bold hover:bg-foreground hover:text-background border-2 border-foreground transition-colors"
            >
              Try Free in Beta
            </Link>
          </div>
        </div>

        <div className="max-w-2xl mx-auto">
          <h3 className="text-2xl font-bold mb-8 uppercase tracking-tighter">FAQ</h3>
          <div className="border-t-2 border-foreground">
            {faqs.map((faq, i) => (
              <div key={i} className="border-b border-border">
                <button
                  type="button"
                  onClick={() => setOpenFaq(openFaq === i ? null : i)}
                  className="w-full py-6 flex justify-between items-center text-left hover:text-secondary transition-colors"
                >
                  <span className="font-bold text-lg">{faq.q}</span>
                  <span className="font-bold text-xl">{openFaq === i ? "-" : "+"}</span>
                </button>
                {openFaq === i && (
                  <div className="pb-6 text-secondary leading-relaxed">{faq.a}</div>
                )}
              </div>
            ))}
          </div>
        </div>
      </section>
    </main>
  );
}
