load("@trizano//discussion.star", "checkpoint")

def _find_entry(entries, pid):
    for e in entries:
        if e.participant.id == pid:
            return e
    return None

def _match_see(prev_win, a, b):
    if a.id not in prev_win or b.id not in prev_win:
        return "none"
    return lambda p: [prev_win[b.id]] if p.id == a.id else [prev_win[a.id]]

def _pick_winner_by_user(room, a, b):
    prompt = "裁判未给出有效胜者，请为「%s vs %s」选择晋级方：" % (a.name, b.name)
    opts = [a.name, b.name]
    while True:
        ans = room.ask_user(prompt, options = opts)
        if ans.choice == a.name:
            return a.id
        if ans.choice == b.name:
            return b.id

def _round_stage(n):
    if n <= 2:
        return "决赛"
    if n <= 4:
        return "半决赛"
    return "四分之一决赛"

def run(room):
    alive = room.by_role("contender")
    prev_win = {}
    while len(alive) > 1:
        room.stage(_round_stage(len(alive)))
        winners = []
        byes = []
        for i in range(0, len(alive), 2):
            if i + 1 == len(alive):
                bye = alive[i]
                room.say("%s 本轮轮空，直接晋级下一轮。" % bye.name)
                byes.append(bye)
                continue
            a, b = alive[i], alive[i + 1]
            g = "%s vs %s" % (a.name, b.name)
            es = room.ask(
                [a, b],
                "请阐述你的方案、核心依据与风险控制；若已看到对手上一场的晋级方案，请针对其薄弱点给出更有说服力的对比与改进。",
                see = _match_see(prev_win, a, b),
                group = g,
            )

            for p in [a, b]:
                if p.id in prev_win:
                    cur = _find_entry(es, p.id)
                    if cur != None:
                        room.link(prev_win[p.id], cur, label = "晋级", kind = "advance")

            verdict = room.ask(
                room.chair,
                "请比较 %s（%s）与 %s（%s）的方案，给出简明评语并在 WINNER 中裁定本场胜者。" % (a.name, a.id, b.name, b.id),
                see = es,
                outputs = {"WINNER": [a.id, b.id]},
                group = g,
            )
            win = verdict[0].fields["WINNER"] if verdict else None
            if win != a.id and win != b.id:
                win = _pick_winner_by_user(room, a, b)

            for e in es:
                if e.participant.id == win:
                    room.mark(e, "winner")
                    prev_win[win] = e
                else:
                    room.mark(e, "eliminated")

            winners.append(a if a.id == win else b)
        alive = byes + winners
        if len(alive) > 1 and not checkpoint(room):
            return

def finale(room):
    room.stage("冠军点评")
    res = room.ask(
        room.chair,
        "作为裁判，请对最终冠军方案作总结点评：1) 胜出关键优势；2) 淘汰方案中值得吸收的亮点；3) 落地实施建议。",
        see = "all",
    )
    room.write("summary.md", res[0].text)
