export type DocumentTemplate = "book" | "minimal" | "academic" | "modern";
export type UserIntent = "Academic" | "Professional" | "Personal";
export type FontPreference = "serif" | "sans";

export interface UserPreferences {
  intent: UserIntent;
  defaultTemplate: DocumentTemplate;
  defaultFont: FontPreference;
  highlightLowConfidence: boolean;
}

const STORAGE_KEY = "inktype_user_preferences_v1";

export const DEFAULT_PREFERENCES: UserPreferences = {
  intent: "Academic",
  defaultTemplate: "book",
  defaultFont: "serif",
  highlightLowConfidence: true,
};

export function loadPreferences(): UserPreferences {
  if (typeof window === "undefined") {
    return DEFAULT_PREFERENCES;
  }
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT_PREFERENCES;
    const parsed = JSON.parse(raw) as Partial<UserPreferences>;
    return {
      intent: parsed.intent || DEFAULT_PREFERENCES.intent,
      defaultTemplate:
        parsed.defaultTemplate === "book" ||
        parsed.defaultTemplate === "academic" ||
        parsed.defaultTemplate === "modern" ||
        parsed.defaultTemplate === "minimal"
          ? parsed.defaultTemplate
          : DEFAULT_PREFERENCES.defaultTemplate,
      defaultFont:
        parsed.defaultFont === "sans" || parsed.defaultFont === "serif"
          ? parsed.defaultFont
          : DEFAULT_PREFERENCES.defaultFont,
      highlightLowConfidence:
        typeof parsed.highlightLowConfidence === "boolean"
          ? parsed.highlightLowConfidence
          : DEFAULT_PREFERENCES.highlightLowConfidence,
    };
  } catch {
    return DEFAULT_PREFERENCES;
  }
}

export function savePreferences(partial: Partial<UserPreferences>): UserPreferences {
  const next = { ...loadPreferences(), ...partial };
  if (typeof window !== "undefined") {
    try {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
      window.dispatchEvent(new CustomEvent("inktype:preferences-updated", { detail: next }));
    } catch {
      // Ignore storage quota errors in restricted browsing modes
    }
  }
  return next;
}
