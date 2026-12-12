import { SignIn } from "@clerk/nextjs";
import Image from "next/image";
import Link from "next/link";
import { AmbientCanvas } from "@/components/AmbientCanvas";
import { IconChevronLeft } from "@/components/Icons";

export default function SignInPage() {
  return (
    <div className="relative min-h-screen flex flex-col justify-between overflow-x-clip">
      <AmbientCanvas />

      <header className="relative z-10 pt-4 px-4 sm:px-6">
        <div className="max-w-5xl mx-auto rounded-full glass-panel px-5 py-2.5 flex items-center justify-between">
          <Link href="/" className="flex items-center hover:opacity-80 transition-opacity">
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
            href="/"
            className="btn-glass inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-full text-[12px] font-medium"
          >
            <IconChevronLeft className="w-3.5 h-3.5" />
            <span>Home</span>
          </Link>
        </div>
      </header>

      <main className="relative z-10 flex-1 flex flex-col items-center justify-center px-4 py-12">
        <div className="w-full max-w-md glass-panel rounded-[32px] p-7 sm:p-9">
          <div className="text-center mb-7">
            <span className="glass-pill inline-block px-3 py-1 rounded-full font-mono text-[11px] uppercase tracking-wider text-slate-600 mb-3">
              Authentication
            </span>
            <h1 className="text-2xl sm:text-3xl font-semibold tracking-[-0.025em] text-slate-950">
              Welcome to InkType
            </h1>
            <p className="text-[13px] text-slate-600 mt-1">
              Sign in to access your typeset library and studio workspace.
            </p>
          </div>

          <div className="w-full">
            <SignIn
              routing="hash"
              fallbackRedirectUrl="/app"
              signUpFallbackRedirectUrl="/welcome"
              appearance={{
                variables: {
                  colorPrimary: "#0F172A",
                  colorBackground: "transparent",
                  borderRadius: "14px",
                },
                elements: {
                  rootBox: "w-full",
                  cardBox: "w-full shadow-none",
                  card: "shadow-none border-0 bg-transparent p-0 w-full",
                  header: "hidden",
                  socialButtonsBlockButton:
                    "bg-white/75 hover:bg-white border border-white/90 text-slate-900 text-[13px] font-medium py-2.5 rounded-xl shadow-xs transition-all",
                  socialButtonsBlockButtonText: "text-[13px] font-medium",
                  dividerRow: "my-5",
                  dividerLine: "bg-slate-900/10 h-[1px]",
                  dividerText:
                    "text-[11px] font-mono text-slate-500 uppercase tracking-wider px-3 bg-transparent",
                  formFieldLabel: "text-[12px] font-medium text-slate-600 mb-1.5",
                  formFieldInput:
                    "bg-white/75 border border-white/95 rounded-xl text-slate-950 text-[13px] py-2.5 px-3.5 focus:bg-white focus:border-slate-900 focus:outline-none transition-all shadow-2xs",
                  formButtonPrimary:
                    "bg-slate-900 hover:bg-slate-800 text-white text-[13px] font-semibold py-3 rounded-xl shadow-md transition-all mt-2",
                  footer: "pt-5 border-t border-slate-900/8 mt-5 bg-transparent",
                  footerAction: "text-[12px] text-slate-600",
                  footerActionLink:
                    "text-[12px] font-semibold text-slate-950 underline hover:opacity-75 ml-1",
                  identityPreviewText: "text-[13px] text-slate-900",
                  identityPreviewEditButton: "text-[12px] text-slate-600 hover:text-slate-950",
                  formFieldAction: "text-[12px] text-slate-600 hover:text-slate-950 underline",
                },
              }}
            />
          </div>
        </div>
      </main>

      <footer className="relative z-10 px-6 py-6 text-center text-[12px] font-mono text-slate-500">
        InkType © {new Date().getFullYear()} · Fine-Press Handwritten Notes
      </footer>
    </div>
  );
}
