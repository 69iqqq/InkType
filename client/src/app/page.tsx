"use client";

import { useState } from "react";
import Link from "next/link";
import Image from "next/image";
import { useAuth } from "@clerk/nextjs";
import { motion } from "framer-motion";
import { AmbientCanvas } from "@/components/AmbientCanvas";
import { IconArrowRight } from "@/components/Icons";

type PreviewTemplate = "book" | "academic" | "minimal" | "modern";

const TEMPLATES: PreviewTemplate[] = ["book", "academic", "minimal", "modern"];

const PREVIEW_CONTENT: Record<
  PreviewTemplate,
  { header: string; title: string; body: string; titleClass: string }
> = {
  book: {
    header: "CHAPTER IV · STOCHASTIC PROCESSES",
    title: "4.1  Continuous-Time Markov Chains",
    body: "Let {X(t), t ≥ 0} denote a continuous-time Markov chain on countable state space S with transition rates λₙ and μₙ.",
    titleClass: "font-serif text-xl font-normal tracking-tight",
  },
  academic: {
    header: "SECTION 2 · KOLMOGOROV EQUATIONS",
    title: "2.1  Forward Differential System",
    body: "Conditioning on the infinitesimal interval (t, t + h), the state probabilities satisfy the forward system:",
    titleClass: "font-serif text-lg font-semibold tracking-tight",
  },
  minimal: {
    header: "LECTURE 09",
    title: "Birth-Death Process Balance",
    body: "Probability flow out of state n equals inflow from adjacent states n − 1 and n + 1.",
    titleClass: "font-sans text-lg font-semibold tracking-[-0.02em]",
  },
  modern: {
    header: "MODEL DYNAMICS",
    title: "State-Space Transition Kernel",
    body: "Compiled locally with Typst into vector diagrams, equations, and structured Markdown.",
    titleClass: "font-sans text-lg font-bold tracking-[-0.025em]",
  },
};

function Navbar() {
  const { isSignedIn } = useAuth();

  return (
    <header className="fixed top-4 inset-x-0 z-50 px-4 sm:px-6">
      <nav className="max-w-5xl mx-auto rounded-2xl glass-panel px-4 sm:px-5 py-2.5 flex items-center justify-between">
        <Link href="/" className="flex items-center hover:opacity-80 transition-opacity">
          <Image
            src="/InkTypeLogo-v2.png"
            alt="InkType"
            width={116}
            height={36}
            className="h-6 w-auto object-contain mix-blend-multiply"
            priority
          />
        </Link>

        <div className="flex items-center gap-2 sm:gap-3">
          <Link
            href="/pricing"
            className="px-3 py-1.5 rounded-xl text-[13px] font-medium text-[#5A606D] hover:text-[#111318] hover:bg-white/60 transition-colors"
          >
            Pricing
          </Link>
          {!isSignedIn && (
            <Link
              href="/signin"
              className="hidden sm:inline-flex px-3 py-1.5 rounded-xl text-[13px] font-medium text-[#5A606D] hover:text-[#111318] hover:bg-white/60 transition-colors"
            >
              Sign in
            </Link>
          )}
          <Link
            href={isSignedIn ? "/app" : "/signin"}
            className="btn-obsidian inline-flex items-center gap-2 px-4 py-2 rounded-xl text-[13px] font-semibold"
          >
            <span>{isSignedIn ? "Workspace" : "Get Started"}</span>
            <IconArrowRight className="w-3.5 h-3.5" />
          </Link>
        </div>
      </nav>
    </header>
  );
}

function Hero() {
  const { isSignedIn } = useAuth();

  return (
    <section className="relative min-h-[82vh] pt-32 pb-16 px-4 sm:px-8 flex flex-col items-center justify-center text-center overflow-hidden">
      <motion.div
        className="pointer-events-none hidden sm:block absolute left-0 bottom-0 h-[55%] md:h-[74%] w-[36vw] md:w-[27vw] z-0 opacity-85"
        initial={{ x: -30, opacity: 0 }}
        animate={{ x: 0, opacity: 0.85 }}
        transition={{ duration: 1, ease: "easeOut" }}
      >
        <Image
          src="/hero-left.webp"
          alt=""
          fill
          priority
          className="object-contain object-left-bottom mix-blend-multiply"
          sizes="28vw"
        />
      </motion.div>

      <motion.div
        className="pointer-events-none hidden sm:block absolute right-0 top-16 h-[28%] md:h-[40%] w-[30vw] md:w-[24vw] z-0 opacity-85"
        initial={{ x: 30, opacity: 0 }}
        animate={{ x: 0, opacity: 0.85 }}
        transition={{ duration: 1, delay: 0.1, ease: "easeOut" }}
      >
        <Image
          src="/hero-right-top.webp"
          alt=""
          fill
          priority
          className="object-contain object-right-top mix-blend-multiply"
          sizes="25vw"
        />
      </motion.div>

      <motion.div
        className="pointer-events-none hidden md:block absolute right-0 bottom-0 h-[42%] w-[28vw] z-0 opacity-80"
        initial={{ x: 30, opacity: 0 }}
        animate={{ x: 0, opacity: 0.8 }}
        transition={{ duration: 1, delay: 0.15, ease: "easeOut" }}
      >
        <Image
          src="/hero-right-bottom.webp"
          alt=""
          fill
          priority
          className="object-contain object-right-bottom mix-blend-multiply"
          sizes="28vw"
        />
      </motion.div>

      <motion.div
        className="relative z-10 max-w-2xl mx-auto flex flex-col items-center"
        initial={{ opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.6, ease: "easeOut" }}
      >
        <h1 className="text-6xl sm:text-7xl md:text-8xl font-bold tracking-[-0.045em] leading-none text-[#111318] mb-5">
          INKTYPE
        </h1>

        <p className="text-base sm:text-lg text-[#5A606D] max-w-md leading-relaxed mb-9">
          Handwritten PDFs, equations, and sketches compiled locally into clean Typst documents.
        </p>

        <div className="glass-well p-1.5 rounded-2xl inline-flex items-center gap-1.5">
          <Link
            href={isSignedIn ? "/app" : "/signin"}
            className="btn-obsidian inline-flex items-center gap-2.5 px-6 py-3 rounded-xl text-[14px] font-semibold"
          >
            <span>{isSignedIn ? "Open Workspace" : "Try InkType"}</span>
            <IconArrowRight className="w-4 h-4" />
          </Link>
        </div>
      </motion.div>
    </section>
  );
}

function StudioPreview() {
  const [template, setTemplate] = useState<PreviewTemplate>("book");
  const [consoleOpen, setConsoleOpen] = useState(true);
  const meta = PREVIEW_CONTENT[template];

  return (
    <section className="relative z-10 px-4 sm:px-8 pb-20">
      <div className="max-w-5xl mx-auto glass-panel rounded-[28px] p-3 sm:p-4">
        <div className="flex flex-wrap items-center justify-between gap-3 px-2.5 pb-3 border-b border-black/[0.06]">
          <div className="flex items-center gap-2">
            <span className="w-2.5 h-2.5 rounded-full glass-well" />
            <span className="w-2.5 h-2.5 rounded-full glass-well" />
            <span className="w-2.5 h-2.5 rounded-full glass-well" />
            <span className="ml-2 font-mono text-[12px] text-[#5A606D]">notes.pdf</span>
          </div>

          <div className="flex items-center gap-2">
            <div className="inline-flex items-center p-1 rounded-xl glass-well">
              {TEMPLATES.map((t) => (
                <button
                  key={t}
                  type="button"
                  onClick={() => setTemplate(t)}
                  className={`px-3 py-1 rounded-lg text-[12px] capitalize transition-all ${
                    template === t
                      ? "skeuo-thumb text-[#111318] font-semibold"
                      : "text-[#5A606D] hover:text-[#111318] font-medium"
                  }`}
                >
                  {t}
                </button>
              ))}
            </div>

            <button
              type="button"
              onClick={() => setConsoleOpen((v) => !v)}
              className={`px-2.5 py-1.5 rounded-xl font-mono text-[11px] font-medium ${
                consoleOpen ? "btn-obsidian" : "btn-glass"
              }`}
            >
              &gt;_
            </button>
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5 pt-3.5">
          <div className="glass-card rounded-2xl p-5 flex flex-col">
            <div className="flex items-center justify-between mb-3 text-[11px] font-mono text-[#5A606D]">
              <span>INPUT</span>
              <span>SCAN</span>
            </div>

            <div className="flex-1 rounded-xl overflow-hidden bg-[#EAE7DF] border border-black/[0.08] shadow-inner flex items-center justify-center p-2">
              <Image
                src="/handwritten-input.jpg"
                alt="Handwritten Markov chain notes"
                width={1024}
                height={478}
                className="w-full h-auto rounded-lg object-contain"
              />
            </div>
          </div>

          <div className="glass-card rounded-2xl p-5 flex flex-col justify-between">
            <div className="flex items-center justify-between mb-3 text-[11px] font-mono text-[#5A606D]">
              <span>OUTPUT</span>
              <span className="uppercase">{template} · TYPST PDF</span>
            </div>

            <div className="rounded-xl bg-white border border-black/[0.07] p-5 shadow-xs">
              <div className="text-[10px] font-mono tracking-widest text-neutral-400 pb-2 mb-3 border-b border-neutral-100">
                {meta.header}
              </div>
              <h3 className={`text-[#111318] mb-1.5 ${meta.titleClass}`}>{meta.title}</h3>
              <p className="text-[12.5px] leading-relaxed text-[#5A606D] mb-3">{meta.body}</p>

              <div className="py-2 px-3 rounded-lg bg-neutral-50 border border-neutral-200/80 font-mono text-[11.5px] text-[#111318] text-center mb-3">
                P&apos;ₙ(t) = −(λₙ + μₙ)Pₙ(t) + λₙ₋₁Pₙ₋₁(t) + μₙ₊₁Pₙ₊₁(t)
              </div>

              <div className="py-2 px-3 rounded-lg border border-neutral-200/70 flex justify-center">
                <svg
                  viewBox="0 0 300 66"
                  className="w-full max-w-[240px] h-auto text-[#111318]"
                  fill="none"
                >
                  <defs>
                    <marker
                      id="min-arrow"
                      viewBox="0 0 10 10"
                      refX="8"
                      refY="5"
                      markerWidth="5"
                      markerHeight="5"
                      orient="auto-start-reverse"
                    >
                      <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="currentColor" />
                    </marker>
                  </defs>
                  <circle cx="48" cy="34" r="14" stroke="currentColor" strokeWidth="1.4" />
                  <circle cx="150" cy="34" r="14" stroke="currentColor" strokeWidth="1.4" />
                  <circle cx="252" cy="34" r="14" stroke="currentColor" strokeWidth="1.4" />
                  <path
                    d="M 64 27 Q 99 10 134 27"
                    stroke="currentColor"
                    strokeWidth="1.25"
                    markerEnd="url(#min-arrow)"
                  />
                  <path
                    d="M 166 27 Q 201 10 236 27"
                    stroke="currentColor"
                    strokeWidth="1.25"
                    markerEnd="url(#min-arrow)"
                  />
                  <path
                    d="M 134 41 Q 99 58 64 41"
                    stroke="currentColor"
                    strokeWidth="1.25"
                    markerEnd="url(#min-arrow)"
                  />
                  <text
                    x="48"
                    y="38"
                    textAnchor="middle"
                    fill="currentColor"
                    className="font-serif text-[11px] font-semibold"
                  >
                    S₀
                  </text>
                  <text
                    x="150"
                    y="38"
                    textAnchor="middle"
                    fill="currentColor"
                    className="font-serif text-[11px] font-semibold"
                  >
                    S₁
                  </text>
                  <text
                    x="252"
                    y="38"
                    textAnchor="middle"
                    fill="currentColor"
                    className="font-serif text-[11px] font-semibold"
                  >
                    S₂
                  </text>
                </svg>
              </div>
            </div>
          </div>
        </div>

        {consoleOpen && (
          <div className="mt-3.5 glass-obsidian rounded-2xl px-4 py-3 font-mono text-[12px] text-neutral-300 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2.5 min-w-0">
              <div className="flex items-center gap-1.5 flex-shrink-0">
                <span className="w-2.5 h-2.5 rounded-full bg-[#FF5F57]" />
                <span className="w-2.5 h-2.5 rounded-full bg-[#FEBC2E]" />
                <span className="w-2.5 h-2.5 rounded-full bg-[#28C840]" />
              </div>
              <span className="text-white font-semibold ml-1">InkType λ</span>
              <span className="truncate text-neutral-400">
                compiled notes.pdf ({template}) — 14 blocks, 1 vector graph in 0.38s
              </span>
              <span className="w-1.5 h-3.5 bg-white/80 animate-cursor flex-shrink-0" />
            </div>
            <span className="text-[11px] text-neutral-500">local engine</span>
          </div>
        )}
      </div>
    </section>
  );
}

function Footer() {
  return (
    <footer className="relative z-10 mt-auto px-4 sm:px-8 pb-6">
      <div className="max-w-5xl mx-auto glass-panel rounded-2xl px-5 py-4 flex flex-col sm:flex-row items-center justify-between gap-3 text-[12px] text-[#5A606D]">
        <span>© {new Date().getFullYear()} InkType · Local OCR &amp; Typst</span>
        <div className="flex items-center gap-5 font-medium">
          <Link href="/pricing" className="hover:text-[#111318] transition-colors">
            Pricing
          </Link>
          <Link href="/signin" className="hover:text-[#111318] transition-colors">
            Sign in
          </Link>
          <Link href="/app" className="hover:text-[#111318] transition-colors">
            Workspace
          </Link>
        </div>
      </div>
    </footer>
  );
}

export default function LandingPage() {
  return (
    <main className="relative min-h-screen w-full flex flex-col overflow-x-clip">
      <AmbientCanvas />
      <Navbar />
      <Hero />
      <StudioPreview />
      <Footer />
    </main>
  );
}
