// Keeps a fold's toggle where the reader clicked it while what it opens or
// closes changes the timeline's height (after Paseo's useDisclosureHold): its
// offset in the view is noted before the change and put back once the change
// is laid out, before it is painted.

import { createContext, use, useLayoutEffect, useRef } from "react";

/** The timeline's scroller, and what the timeline does once a disclosure moved what it shows. */
export interface DisclosureHost {
  scroller: () => HTMLElement;
  /** The reader changed the view: the timeline follows the end only while it is still within reach. */
  settled: () => void;
}

export const DisclosureContext = createContext<DisclosureHost | null>(null);

const topIn = (el: Element, scroller: HTMLElement) => el.getBoundingClientRect().top - scroller.getBoundingClientRect().top;

/** toggle, keeping the element clicked in place on screen. Outside a timeline it is toggle alone. */
export function useDisclosureHold(toggle: () => void): (e: { currentTarget: Element }) => void {
  const host = use(DisclosureContext);
  const held = useRef<{ el: Element; top: number }>(undefined);
  useLayoutEffect(() => {
    const h = held.current;
    if (!h) return;
    held.current = undefined;
    const scroller = host!.scroller();
    scroller.scrollTop += topIn(h.el, scroller) - h.top;
    host!.settled();
  });
  return (e) => {
    if (host) held.current = { el: e.currentTarget, top: topIn(e.currentTarget, host.scroller()) };
    toggle();
  };
}
