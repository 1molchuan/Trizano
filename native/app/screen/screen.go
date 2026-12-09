// Package screen says how much room the window has.
package screen

// WideMin is the width in DIPs from which the sessions and the open session
// show side by side: the web's md breakpoint (useIsMobile is max-md, which the
// sidebar and the panes both follow, so a window is a phone under it for
// both), and a hardware keyboard is likely.
const WideMin = 768
