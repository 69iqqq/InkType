export {};

interface ClerkSession {
  getToken: () => Promise<string | null>;
}

interface ClerkGlobal {
  session?: ClerkSession | null;
}

declare global {
  interface Window {
    Clerk?: ClerkGlobal;
  }
}
