// The mouse wheel in a terminal the node keeps in tmux. tmux draws on the
// alternate screen, where xterm has no history to scroll and would send arrow
// keys, which in a shell go through its past commands. The wheel goes to tmux
// as keys of its own instead, bound in server/node/terminal/tmux_wheel.go: they
// scroll its history, or become arrow keys for a full-screen program.

const WHEEL_UP = "\x1b[1;9001~";
const WHEEL_DOWN = "\x1b[1;9002~";
/** Leaves the history, if tmux is in it; ahead of typed input, which tmux would take for its own keys there. */
export const WHEEL_END = "\x1b[1;9003~";

type Wheel = Pick<WheelEvent, "deltaY" | "deltaMode">;

/**
 * Adds up wheel events and turns them into the keys to send at once, one per
 * whole line: a trackpad fires many small events, which are neither a message
 * each nor lost to rounding.
 */
export class WheelLines {
  private lines = 0;

  add(e: Wheel, cellHeight: number, rows: number) {
    // deltaMode counts pixels (0), lines (1) or pages (2).
    this.lines += e.deltaMode === 0 ? e.deltaY / cellHeight : e.deltaMode === 1 ? e.deltaY : e.deltaY * rows;
  }

  /** The keys for the whole lines so far, a screen at most; the part of a line left counts towards the next. */
  take(rows: number): string {
    const whole = Math.trunc(this.lines);
    this.lines -= whole;
    return (whole < 0 ? WHEEL_UP : WHEEL_DOWN).repeat(Math.min(Math.abs(whole), rows));
  }
}
