/** One bar for the whole window: a segment per category in its color, the free space left as the track. */
export function ContextBar({ segments }: { segments: { id: string; share: number; color: string }[] }) {
  return (
    <div className="mx-2 mt-1.5 flex h-1.5 gap-px overflow-hidden rounded-full bg-ctx-track">
      {segments.map((s) => (
        <span key={s.id} className="shrink-0" style={{ flexBasis: `${s.share * 100}%`, background: s.color }} />
      ))}
    </div>
  );
}
