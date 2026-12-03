const READER_GOOGLE_FONTS: Record<string, string> = {
  Inter: "Inter:wght@400;500;600;700",
  Lora: "Lora:ital,wght@0,400;0,500;0,600;0,700;1,400",
  Merriweather: "Merriweather:ital,wght@0,300;0,400;0,700;1,300",
  "Noto Sans": "Noto+Sans:wght@300;400;500;600;700",
  "Open Sans": "Open+Sans:wght@300;400;500;600;700",
  Quicksand: "Quicksand:wght@400;500;600;700",
  Roboto: "Roboto:wght@300;400;500;700",
};

const loadedFonts = new Set<string>(["Inter"]);

/**
 * Dynamically injects a Google Fonts stylesheet for non-default reader fonts
 * so initial app load never blocks on reader-only typography.
 */
export function ensureReaderFontLoaded(fontFamily?: string): void {
  if (typeof document === "undefined" || !fontFamily) return;

  for (const [name, query] of Object.entries(READER_GOOGLE_FONTS)) {
    if (!fontFamily.includes(name) || loadedFonts.has(name)) continue;
    loadedFonts.add(name);
    const id = `novelhub-font-${name.toLowerCase().replace(/\s+/g, "-")}`;
    if (document.getElementById(id)) continue;
    const link = document.createElement("link");
    link.id = id;
    link.rel = "stylesheet";
    link.href = `https://fonts.googleapis.com/css2?family=${query}&display=swap`;
    document.head.appendChild(link);
  }
}
