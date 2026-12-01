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
    <main className="min-h-full w-full flex flex-col bg-background text-foreground">
      <nav className="p-6 md:p-12 flex items-center justify-between">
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
          href="/app"
          className="text-xs font-bold uppercase tracking-widest text-secondary hover:text-foreground transition-colors"
        >
          Skip -&gt;
        </Link>
      </nav>

      <div className="flex-1 flex items-center justify-center p-6">
        <div className="w-full max-w-2xl">
          <div className="flex items-center justify-between text-xs font-bold text-secondary tracking-widest mb-12">
            <span>STEP 0{step} / 02</span>
            {step === 2 && (
              <button
                type="button"
                onClick={() => setStep(1)}
                className="hover:text-foreground transition-colors uppercase"
              >
                &lt;- Back
              </button>
            )}
          </div>

          {step === 1 && (
            <div className="animate-in fade-in duration-300">
              <h1 className="text-4xl md:text-5xl font-bold mb-12 tracking-tighter">
                How do you plan to use InkType?
              </h1>

              <div className="grid md:grid-cols-3 gap-6 mb-12">
                {(["Academic", "Professional", "Personal"] as UserIntent[]).map((intent) => (
                  <button
                    key={intent}
                    type="button"
                    onClick={() => handleSelectIntent(intent)}
                    className="border-2 border-border hover:border-foreground p-8 text-left transition-colors flex flex-col justify-between h-40 group"
                  >
                    <div>
                      <span className="font-bold text-xl block">{intent}</span>
                      <span className="text-xs text-secondary capitalize mt-1 block">
                        {INTENT_TO_TEMPLATE[intent]} template
                      </span>
                    </div>
                    <span className="text-secondary group-hover:translate-x-1 transition-transform">
                      -&gt;
                    </span>
                  </button>
                ))}
              </div>
            </div>
          )}

          {step === 2 && (
            <div className="animate-in fade-in duration-300">
              <h1 className="text-4xl md:text-5xl font-bold mb-12 tracking-tighter">
                Select your default export style.
              </h1>

              <div className="grid md:grid-cols-2 gap-6 mb-12">
                <button
                  type="button"
                  onClick={() => handleSelectFont("serif")}
                  className="border-2 border-border hover:border-foreground p-8 text-left transition-colors group"
                >
                  <div className="font-serif text-3xl mb-4 group-hover:underline">Serif</div>
                  <div className="text-sm text-secondary font-sans">
                    Best for academic papers, proofs, and structured essays.
                  </div>
                </button>
                <button
                  type="button"
                  onClick={() => handleSelectFont("sans")}
                  className="border-2 border-border hover:border-foreground p-8 text-left transition-colors group"
                >
                  <div className="font-sans text-3xl mb-4 group-hover:underline">Sans-Serif</div>
                  <div className="text-sm text-secondary font-sans">
                    Best for technical notes, documentation, and modern reports.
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
