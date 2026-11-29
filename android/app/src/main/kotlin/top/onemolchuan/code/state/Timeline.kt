package top.onemolchuan.code.state

import com.google.protobuf.Timestamp
import molchuan.node.v1.Item
import molchuan.node.v1.ItemDelta
import molchuan.node.v1.ItemsChanged
import molchuan.node.v1.Session
import molchuan.node.v1.SlashCommand

/** An opened session's items and reported slash commands at revision rev. */
data class Timeline(val rev: Long, val items: List<Item>, val commands: List<SlashCommand> = emptyList())

/** The outcome of applying a timeline event: the next timeline, or what to do instead. */
sealed interface Step {
    data class Next(val timeline: Timeline) : Step

    /** Already reflected in the timeline. */
    data object Stale : Step

    /** Events were missed: reload the timeline. */
    data object Gap : Step
}

fun Timeline.apply(ev: ItemsChanged): Step = position(ev.rev) ?: run {
    val removed = ev.removeList.toSet()
    val items = items.filterNot { it.id in removed }.toMutableList()
    for (item in ev.upsertList) {
        val i = items.indexOfFirst { it.id == item.id }
        if (i == -1) items += item else items[i] = item
    }
    Step.Next(Timeline(ev.rev, items, commands))
}

fun Timeline.apply(ev: ItemDelta): Step = position(ev.rev)
    ?: Step.Next(Timeline(ev.rev, items.map { if (it.id == ev.item) it.appended(ev.text) else it }, commands))

private fun Timeline.position(rev: Long): Step? = when {
    rev <= this.rev -> Step.Stale
    rev == this.rev + 1 -> null
    else -> Step.Gap
}

/** Streams text into the field each item type designates for deltas. */
private fun Item.appended(text: String): Item = when (bodyCase) {
    Item.BodyCase.TEXT -> toBuilder().setText(this.text.toBuilder().setText(this.text.text + text)).build()
    Item.BodyCase.REASONING -> toBuilder().setReasoning(reasoning.toBuilder().setText(reasoning.text + text)).build()
    Item.BodyCase.TOOL -> toBuilder().setTool(tool.toBuilder().setOutput(tool.output + text)).build()
    else -> this
}

/** Sessions are replaced whole; an older copy than the one held is ignored. */
fun newer(held: Session?, incoming: Session): Boolean =
    held == null || compare(incoming.updateTime, held.updateTime) >= 0

private fun compare(a: Timestamp, b: Timestamp): Int =
    if (a.seconds != b.seconds) a.seconds.compareTo(b.seconds) else a.nanos.compareTo(b.nanos)
