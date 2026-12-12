import type { Metadata } from "next";
import { ClerkProvider } from "@clerk/nextjs";
import "./globals.css";

export const metadata: Metadata = {
  title: "InkType — Handwritten Notes to Fine-Press Typst PDFs",
  description:
    "Transform messy handwritten PDFs, equations, and sketches into publication-grade Typst documents and clean Markdown.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <ClerkProvider>
      <html lang="en" className="h-full">
        <body className="font-sans antialiased h-full text-[#0F172A] bg-[#F4F5F8] selection:bg-slate-900 selection:text-white">
          {children}
        </body>
      </html>
    </ClerkProvider>
  );
}
