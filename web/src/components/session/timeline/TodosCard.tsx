import { CheckCircle2Icon, CircleIcon } from "lucide-react";

import { TodoState, type Todo } from "@trizano/proto/node/v1/item";

import { Spinner } from "~/components/ui/spinner";
import { cn } from "~/lib/utils";

export function TodosCard({ todos }: { todos: Todo[] }) {
  const done = todos.filter((t) => t.state === TodoState.COMPLETED).length;
  return (
    <div className="rounded-card border border-border bg-card p-3">
      <p className="mb-2 flex items-center justify-between text-muted-foreground text-xs">
        <span>本轮步骤</span>
        <span className="tabular-nums">
          {done}/{todos.length}
        </span>
      </p>
      <ul className="flex flex-col gap-1.5">
        {todos.map((t, i) => (
          <li key={i} className="flex items-start gap-2 text-sm">
            <TodoMark state={t.state} />
            <span className={cn(t.state === TodoState.COMPLETED && "text-muted-foreground line-through")}>{t.text}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

function TodoMark({ state }: { state: TodoState }) {
  switch (state) {
    case TodoState.COMPLETED:
      return <CheckCircle2Icon className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />;
    case TodoState.IN_PROGRESS:
      return <Spinner className="mt-0.5 size-3.5 shrink-0 text-foreground" />;
    default:
      return <CircleIcon className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />;
  }
}
