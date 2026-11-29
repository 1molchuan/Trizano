// What the device the page runs on is, where the UI has to differ.

/** A Mac, where mod is ⌘; iPhones and iPads say "like Mac OS X" too. */
export const isMac = /Mac/.test(navigator.userAgent) && !/iPhone|iPad/.test(navigator.userAgent);
