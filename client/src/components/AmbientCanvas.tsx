import React from "react";

export function AmbientCanvas({
  variant = "default",
}: {
  variant?: "default" | "workspace";
}) {
  return (
    <div
      aria-hidden="true"
      className="pointer-events-none fixed inset-0 z-0 overflow-hidden bg-[#F1F2F4]"
    >
      <div
        className="absolute inset-0"
        style={{
          background:
            variant === "workspace"
              ? "radial-gradient(120% 90% at 50% 0%, #FFFFFF 0%, #F2F3F5 55%, #E7E9EE 100%)"
              : "radial-gradient(110% 80% at 50% 8%, #FFFFFF 0%, #F3F4F6 58%, #E8EAEF 100%)",
        }}
      />

      <div className="absolute -top-32 left-1/2 -translate-x-1/2 w-[56rem] h-[28rem] rounded-full bg-white/80 blur-[90px]" />
      <div className="absolute bottom-0 right-1/4 w-[38rem] h-[24rem] rounded-full bg-stone-200/45 blur-[110px]" />

      <div
        className="absolute inset-0 bg-draft-grid"
        style={{
          maskImage: "radial-gradient(ellipse 80% 70% at 50% 42%, #000 30%, transparent 100%)",
          WebkitMaskImage:
            "radial-gradient(ellipse 80% 70% at 50% 42%, #000 30%, transparent 100%)",
        }}
      />
    </div>
  );
}
