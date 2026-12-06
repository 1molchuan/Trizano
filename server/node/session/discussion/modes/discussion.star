# Built-in helper library loaded via:
#   load("@trizano//discussion.star", "all_pass", "converged", "majority", "count", "can_stop", "checkpoint")

def all_pass(entries):
    """Return True when entries is non-empty and every entry has STATUS == 'PASS'."""
    if not entries:
        return False
    for e in entries:
        if e.fields.get("STATUS") != "PASS":
            return False
    return True

def converged(entries, key = "STANCE"):
    """Return True when at least two entries agree on normalized key with none BLOCKED."""
    if len(entries) < 2:
        return False
    first = ""
    for e in entries:
        if e.fields.get("STATUS") == "BLOCKED":
            return False
        raw = e.fields.get(key)
        if raw == None:
            return False
        norm = normalize_stance(str(raw))
        if not norm:
            return False
        if not first:
            first = norm
        elif norm != first:
            return False
    return first != ""

def majority(entries, key):
    """Return the value that appears strictly more than half the time, or None."""
    if not entries:
        return None
    counts = {}
    for e in entries:
        v = e.fields.get(key)
        if v == None:
            continue
        counts[v] = counts.get(v, 0) + 1
    threshold = len(entries) / 2
    for v, n in counts.items():
        if n > threshold:
            return v
    return None

def count(entries, key, value):
    """Return how many entries have fields[key] == value."""
    total = 0
    for e in entries:
        if e.fields.get(key) == value:
            total += 1
    return total

def can_stop(room):
    """Return True when no pending user steers are waiting to be discussed."""
    return len(room.steers) == 0

def checkpoint(room, question = "本轮结束，接下来？"):
    """Pause between rounds when room.human is True to continue, follow up, or summarize."""
    if not room.human:
        return True
    while True:
        ans = room.ask_user(
            question + "\n（也可以直接输入问题追问全员，或 @成员 单独追问）",
            options = ["继续下一轮", "追问指定成员", "现在总结"],
        )
        if ans.choice == "现在总结":
            return False
        if ans.choice == "继续下一轮" or (ans.choice == "" and ans.text == ""):
            return True
        if ans.choice == "追问指定成员":
            picked = room.ask_user(
                "勾选要追问的成员，并在输入框写下问题：",
                options = [p.name for p in room.participants],
                multi_select = True,
            )
            targets = [p for p in room.participants if p.name in picked.choices]
            if not targets or not picked.text:
                continue
            text = picked.text
        else:
            targets = parse_mentions(ans.text, room.participants) or room.participants
            text = ans.text
        room.ask(targets, "用户追问：" + text, see = "new", group = "人工追问")
