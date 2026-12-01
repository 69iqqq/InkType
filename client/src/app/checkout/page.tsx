"use client";

import Link from "next/link";
import Image from "next/image";

export default function CheckoutPage() {
  return (
    <main className="min-h-full w-full flex flex-col bg-background text-foreground">
      <nav className="flex items-center justify-between px-6 py-6 md:px-12 border-b border-border">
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
          href="/pricing"
          className="text-xs font-bold uppercase tracking-widest text-secondary hover:text-foreground transition-colors"
        >
          &lt;- Pricing
        </Link>
      </nav>

      <div className="flex-1 flex items-center justify-center p-6">
        <div className="w-full max-w-md border-2 border-foreground p-8 md:p-10 text-center">
          <div className="inline-block px-3 py-1 mb-6 text-[10px] font-bold uppercase tracking-widest border border-border bg-sidebar text-secondary">
            Open Beta
          </div>
          <h1 className="text-2xl font-bold mb-4 uppercase tracking-tight">
            All Features Unlocked
          </h1>
          <p className="text-secondary text-xs leading-relaxed mb-8">
            Paid billing is not enabled yet. During open beta, all templates (Book, Academic,
            Minimal, Modern), inline editing, and PDF/Markdown exports are free to use.
          </p>
          <Link
            href="/app"
            className="inline-block w-full px-6 py-3.5 bg-foreground text-background text-xs font-bold uppercase tracking-widest hover:opacity-90 transition-opacity"
          >
            Open Workspace -&gt;
          </Link>
        </div>
      </div>
    </main>
  );
}
