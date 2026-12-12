"use client";

import Link from "next/link";
import Image from "next/image";
import { useState } from "react";
import { useAuth } from "@clerk/nextjs";
import { AmbientCanvas } from "@/components/AmbientCanvas";
import {
  IconArrowRight,
  IconChevronDown,
  IconChevronLeft,
} from "@/components/Icons";

export default function PricingPage() {
  const [openFaq, setOpenFaq] = useState<number | null>(0);
  const { isSignedIn } = useAuth();

  const faqs = [
    {
      q: "Is InkType free right now?",
      a: "Yes — all templates (Book, Academic, Minimal, Modern), vector SVG graphs, and exports are unlocked during open beta.",
    },
    {
      q: "What limits apply per upload?",
      a: "PDFs up to 50 pages and 50 MB per document.",
    },
    {
      q: "What export formats are supported?",
      a: "Typst-compiled PDFs (Book, Academic, Minimal, Modern) and clean structured Markdown.",
    },
  ];

  return (
    <main className="relative min-h-screen w-full flex flex-col overflow-x-clip">
      <AmbientCanvas />

      <header className="sticky top-4 z-50 px-4 sm:px-6">
        <nav className="max-w-6xl mx-auto rounded-full glass-panel px-5 py-2.5 flex items-center justify-between">
          <Link href="/" className="hover:opacity-80 transition-opacity">
            <Image
              src="/InkTypeLogo-v2.png"
              alt="InkType"
              width={118}
              height={36}
              className="h-6 w-auto object-contain mix-blend-multiply"
              priority
            />
          </Link>
          <Link
            href={isSignedIn ? "/app" : "/"}
            className="btn-glass inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-full text-[12px] font-medium"
          >
            <IconChevronLeft className="w-3.5 h-3.5" />
            <span>{isSignedIn ? "Workspace" : "Back"}</span>
          </Link>
        </nav>
      </header>

      <section className="relative z-10 px-4 sm:px-8 py-16 md:py-24 max-w-5xl mx-auto w-full">
        <div className="flex flex-col items-center mb-16 text-center">
          <span className="glass-pill px-3.5 py-1 rounded-full font-mono text-[11px] uppercase tracking-wider text-slate-600 mb-4">
            Open Beta Pricing
          </span>
          <h1 className="text-4xl sm:text-5xl font-semibold tracking-[-0.03em] text-slate-950 mb-3">
            Pricing
          </h1>
          <p className="text-base text-slate-600 max-w-md leading-relaxed">
            Free while in open beta.
          </p>
        </div>

        <div className="grid md:grid-cols-2 gap-6 mb-20">
          {/* Free Crystal Glass Card */}
          <div className="glass-panel rounded-[32px] p-8 sm:p-10 flex flex-col">
            <div className="flex items-center justify-between mb-6">
              <div>
                <h2 className="text-2xl font-semibold tracking-[-0.02em] text-slate-950">Free</h2>
                <p className="text-[12px] font-mono uppercase tracking-wider text-slate-500 mt-0.5">
                  Open Beta
                </p>
              </div>
              <span className="px-3 py-1 rounded-full bg-emerald-500/12 border border-emerald-500/25 text-emerald-700 text-[11px] font-semibold">
                Unlocked Now
              </span>
            </div>

            <div className="text-5xl sm:text-6xl font-semibold tracking-[-0.035em] text-slate-950 mb-8 tabular-nums">
              $0
              <span className="text-base font-normal text-slate-500 ml-1">/mo</span>
            </div>

            <ul className="flex flex-col gap-4 mb-9 flex-1 text-[14px]">
              <li className="flex justify-between border-b border-slate-900/[0.07] pb-3.5">
                <span className="text-slate-600">Templates</span>
                <span className="font-medium text-slate-950">Book, Academic, Minimal, Modern</span>
              </li>
              <li className="flex justify-between border-b border-slate-900/[0.07] pb-3.5">
                <span className="text-slate-600">Max File Size</span>
                <span className="font-mono text-[13px] font-medium text-slate-950">
                  50 MB · 50 pages
                </span>
              </li>
              <li className="flex justify-between border-b border-slate-900/[0.07] pb-3.5">
                <span className="text-slate-600">Export Formats</span>
                <span className="font-medium text-slate-950">Typst PDF &amp; Markdown</span>
              </li>
              <li className="flex justify-between">
                <span className="text-slate-600">Live Terminal</span>
                <span className="font-mono text-[13px] font-medium text-slate-950">InkType λ</span>
              </li>
            </ul>

            <Link
              href={isSignedIn ? "/app" : "/signin"}
              className="btn-obsidian w-full py-3.5 rounded-2xl text-[14px] font-semibold inline-flex items-center justify-center gap-2"
            >
              <span>{isSignedIn ? "Open Workspace" : "Get Started Free"}</span>
              <IconArrowRight className="w-4 h-4" />
            </Link>
          </div>

          {/* Pro Smoked-Obsidian Glass Card */}
          <div className="glass-obsidian rounded-[32px] p-8 sm:p-10 flex flex-col text-white">
            <div className="flex items-center justify-between mb-6">
              <div>
                <h2 className="text-2xl font-semibold tracking-[-0.02em]">Pro</h2>
                <p className="text-[12px] font-mono uppercase tracking-wider text-slate-400 mt-0.5">
                  Coming Soon
                </p>
              </div>
              <span className="px-3 py-1 rounded-full bg-white/10 border border-white/15 text-[11px] font-medium text-slate-200">
                Research Tier
              </span>
            </div>

            <div className="text-5xl sm:text-6xl font-semibold tracking-[-0.035em] mb-8 tabular-nums">
              $10
              <span className="text-base font-normal text-slate-400 ml-1">/mo</span>
            </div>

            <ul className="flex flex-col gap-4 mb-9 flex-1 text-[14px]">
              <li className="flex justify-between border-b border-white/10 pb-3.5">
                <span className="text-slate-400">Hosted Workers</span>
                <span className="font-medium text-white">Dedicated Queue</span>
              </li>
              <li className="flex justify-between border-b border-white/10 pb-3.5">
                <span className="text-slate-400">Document Length</span>
                <span className="font-mono text-[13px] font-medium text-white">200+ Pages</span>
              </li>
              <li className="flex justify-between border-b border-white/10 pb-3.5">
                <span className="text-slate-400">Custom Typst Preamble</span>
                <span className="font-medium text-white">Included</span>
              </li>
              <li className="flex justify-between">
                <span className="text-slate-400">API Access</span>
                <span className="font-medium text-white">Included</span>
              </li>
            </ul>

            <Link
              href={isSignedIn ? "/checkout" : "/signin"}
              className="w-full py-3.5 rounded-2xl bg-white text-slate-950 hover:bg-slate-100 text-[14px] font-semibold text-center transition-all"
            >
              Try Free in Beta
            </Link>
          </div>
        </div>

        <div className="max-w-2xl mx-auto">
          <h3 className="text-2xl font-semibold tracking-[-0.02em] text-slate-950 mb-5 text-center">
            Frequently Asked Questions
          </h3>
          <div className="glass-panel rounded-3xl divide-y divide-slate-900/[0.07] px-6">
            {faqs.map((faq, i) => {
              const isOpen = openFaq === i;
              return (
                <div key={i}>
                  <button
                    type="button"
                    onClick={() => setOpenFaq(isOpen ? null : i)}
                    className="w-full py-5 flex justify-between items-center text-left gap-4 hover:opacity-80 transition-opacity"
                  >
                    <span className="font-semibold text-[15px] text-slate-950">{faq.q}</span>
                    <IconChevronDown
                      className={`w-4 h-4 text-slate-500 transition-transform duration-150 ${
                        isOpen ? "rotate-180" : ""
                      }`}
                    />
                  </button>
                  {isOpen && (
                    <div className="pb-5 text-[14px] text-slate-600 leading-relaxed">{faq.a}</div>
                  )}
                </div>
              );
            })}
          </div>
        </div>
      </section>
    </main>
  );
}
