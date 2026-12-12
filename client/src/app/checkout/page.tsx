"use client";

import Link from "next/link";
import Image from "next/image";
import { AmbientCanvas } from "@/components/AmbientCanvas";
import { IconArrowRight, IconChevronLeft } from "@/components/Icons";

export default function CheckoutPage() {
  return (
    <main className="relative min-h-screen w-full flex flex-col overflow-x-clip">
      <AmbientCanvas />

      <header className="relative z-10 pt-4 px-4 sm:px-6">
        <nav className="max-w-5xl mx-auto rounded-full glass-panel px-5 py-2.5 flex items-center justify-between">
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
            href="/pricing"
            className="btn-glass inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-full text-[12px] font-medium"
          >
            <IconChevronLeft className="w-3.5 h-3.5" />
            <span>Pricing</span>
          </Link>
        </nav>
      </header>

      <div className="relative z-10 flex-1 flex items-center justify-center p-5">
        <div className="w-full max-w-md glass-panel rounded-[32px] p-8 sm:p-10 text-center">
          <span className="glass-pill inline-block px-3.5 py-1 mb-5 rounded-full font-mono text-[11px] uppercase tracking-wider text-slate-600">
            Open Beta
          </span>
          <h1 className="text-2xl sm:text-3xl font-semibold tracking-[-0.025em] text-slate-950 mb-3">
            All Features Unlocked
          </h1>
          <p className="text-slate-600 text-[14px] leading-relaxed mb-8">
            Paid billing is not enabled yet. During open beta, all templates (Book, Academic,
            Minimal, Modern), inline editing, vector SVG diagrams, and PDF/Markdown exports are
            completely free.
          </p>
          <Link
            href="/app"
            className="btn-obsidian w-full py-3.5 px-6 rounded-2xl text-[14px] font-semibold inline-flex items-center justify-center gap-2"
          >
            <span>Open Workspace</span>
            <IconArrowRight className="w-4 h-4" />
          </Link>
        </div>
      </div>
    </main>
  );
}
