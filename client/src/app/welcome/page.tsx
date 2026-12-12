"use client";

import React, { useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  DocumentTemplate,
  FontPreference,
  UserIntent,
  savePreferences,
} from "@/lib/preferences";
import { AmbientCanvas } from "@/components/AmbientCanvas";
import { IconArrowRight, IconChevronLeft } from "@/components/Icons";

const INTENT_TO_TEMPLATE: Record<UserIntent, DocumentTemplate> = {
  Academic: "book",
  Professional: "modern",
  Personal: "book",
};

export default function WelcomePage() {
  const [step, setStep] = useState(1);
  const [selectedIntent, setSelectedIntent] = useState<UserIntent>("Academic");
  const router = useRouter();

  const handleSelectIntent = (intent: UserIntent) => {
    setSelectedIntent(intent);
    savePreferences({
      intent,
      defaultTemplate: INTENT_TO_TEMPLATE[intent],
    });
    setStep(2);
  };

  const handleSelectFont = (font: FontPreference) => {
    savePreferences({
      intent: selectedIntent,
      defaultFont: font,
      defaultTemplate:
        font === "serif" && selectedIntent === "Academic"
          ? "academic"
          : font === "sans"
          ? "modern"
          : INTENT_TO_TEMPLATE[selectedIntent],
    });
    router.push("/app");
  };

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
            href="/app"
            className="btn-glass inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-full text-[12px] font-medium"
          >
            <span>Skip</span>
            <IconArrowRight className="w-3.5 h-3.5" />
          </Link>
        </nav>
      </header>

      <div className="relative z-10 flex-1 flex items-center justify-center p-4 sm:p-8">
        <div className="w-full max-w-2xl glass-panel rounded-[32px] p-7 sm:p-11">
          <div className="flex items-center justify-between text-[12px] font-mono text-slate-500 mb-8">
            <span className="glass-pill px-3 py-1 rounded-full">STEP 0{step} / 02</span>
            {step === 2 && (
              <button
                type="button"
                onClick={() => setStep(1)}
                className="btn-glass inline-flex items-center gap-1 px-3 py-1 rounded-full text-[12px] font-sans font-medium"
              >
                <IconChevronLeft className="w-3.5 h-3.5" />
                <span>Back</span>
              </button>
            )}
          </div>

          {step === 1 && (
            <div>
              <h1 className="text-3xl sm:text-4xl font-semibold tracking-[-0.03em] text-slate-950 mb-3">
                How do you plan to use InkType?
              </h1>
              <p className="text-slate-600 text-[15px] mb-8">
                We&apos;ll pre-select your default Typst template to fit your notes.
              </p>

              <div className="grid sm:grid-cols-3 gap-4">
                {(["Academic", "Professional", "Personal"] as UserIntent[]).map((intent) => (
                  <button
                    key={intent}
                    type="button"
                    onClick={() => handleSelectIntent(intent)}
                    className="glass-card rounded-2xl p-6 text-left flex flex-col justify-between h-40 group cursor-pointer"
                  >
                    <div>
                      <span className="font-semibold text-lg text-slate-950 block">{intent}</span>
                      <span className="text-[12px] font-mono text-slate-500 capitalize mt-1 block">
                        {INTENT_TO_TEMPLATE[intent]} template
                      </span>
                    </div>
                    <span className="text-slate-500 group-hover:text-slate-950 group-hover:translate-x-1 transition-all inline-flex">
                      <IconArrowRight className="w-4 h-4" />
                    </span>
                  </button>
                ))}
              </div>
            </div>
          )}

          {step === 2 && (
            <div>
              <h1 className="text-3xl sm:text-4xl font-semibold tracking-[-0.03em] text-slate-950 mb-3">
                Select your default style.
              </h1>
              <p className="text-slate-600 text-[15px] mb-8">
                You can switch templates on any uploaded document in a single click.
              </p>

              <div className="grid sm:grid-cols-2 gap-4">
                <button
                  type="button"
                  onClick={() => handleSelectFont("serif")}
                  className="glass-card rounded-2xl p-7 text-left group cursor-pointer"
                >
                  <div className="font-serif text-3xl text-slate-950 mb-3">Serif</div>
                  <div className="text-[14px] text-slate-600 leading-relaxed">
                    Best for fine-press books, mathematical proofs, and structured academic essays.
                  </div>
                </button>
                <button
                  type="button"
                  onClick={() => handleSelectFont("sans")}
                  className="glass-card rounded-2xl p-7 text-left group cursor-pointer"
                >
                  <div className="font-sans text-3xl font-semibold tracking-[-0.02em] text-slate-950 mb-3">
                    Sans-Serif
                  </div>
                  <div className="text-[14px] text-slate-600 leading-relaxed">
                    Best for technical briefs, engineering documentation, and modern reports.
                  </div>
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </main>
  );
}
