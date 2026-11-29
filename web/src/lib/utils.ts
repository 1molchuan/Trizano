import { type CxOptions, cx } from "class-variance-authority";
import { extendTailwindMerge } from "tailwind-merge";

// Register the custom font sizes, radii and shadows so tailwind-merge does not
// read text-2xs as a color or keep rounded-lg next to rounded-card.
const twMerge = extendTailwindMerge({
  extend: {
    theme: {
      text: ["2xs", "3xs"],
      radius: ["card", "composer", "menu"],
      shadow: ["card-ring", "composer", "composer-focus", "panel", "panel-sm", "focus"],
    },
  },
});

export function cn(...inputs: CxOptions) {
  return twMerge(cx(inputs));
}

export function isMacPlatform(platform: string): boolean {
  return /mac|iphone|ipad|ipod/i.test(platform);
}

/** The key belongs to an IME composition; Safari sends the Enter or Esc that ends one as keyCode 229. */
export function isComposing(e: KeyboardEvent): boolean {
  return e.isComposing || e.keyCode === 229;
}
