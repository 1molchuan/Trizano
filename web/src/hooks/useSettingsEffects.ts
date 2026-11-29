// Applies the device settings that restyle the whole page: each one sets a
// CSS variable or attribute on <html>, and components only read those.

import { useEffect } from "react";

import { useSetting, type DeviceSettings } from "~/lib/settings";

const CHAT_WIDTH: Record<DeviceSettings["chatWidth"], string> = {
  comfortable: "46rem",
  wide: "60rem",
  full: "100%",
};

/** Rem sizes are drawn at 14px; the root font size scales them all. */
const BASE_FONT_SIZE = 14;

/** Called once by the root component. */
export function useSettingsEffects() {
  const chatWidth = useSetting("chatWidth");
  const uiFontSize = useSetting("uiFontSize");
  const codeFontSize = useSetting("codeFontSize");
  const codeFontFamily = useSetting("codeFontFamily");
  const codeWrap = useSetting("codeWrap");
  const root = document.documentElement;

  useEffect(() => {
    root.style.setProperty("--chat-content-max-width", CHAT_WIDTH[chatWidth]);
  }, [root, chatWidth]);
  useEffect(() => {
    root.style.fontSize = `${(uiFontSize / BASE_FONT_SIZE) * 100}%`;
  }, [root, uiFontSize]);
  useEffect(() => {
    root.style.setProperty("--code-font-size", `${codeFontSize}px`);
  }, [root, codeFontSize]);
  useEffect(() => {
    if (codeFontFamily) root.style.setProperty("--font-mono", `"${codeFontFamily}", var(--font-mono-stack)`);
    else root.style.removeProperty("--font-mono");
  }, [root, codeFontFamily]);
  useEffect(() => {
    root.toggleAttribute("data-code-wrap", codeWrap);
  }, [root, codeWrap]);
}
