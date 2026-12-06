package top.onemolchuan.code.state

import com.google.protobuf.Timestamp
import trizano.node.v1.Item
import trizano.node.v1.ItemDelta
import trizano.node.v1.ItemsChanged
import trizano.node.v1.Session
import trizano.node.v1.SlashCommand

/**
 * An opened session's items and reported slash commands at revision rev.
 * earlier counts the turns before the items that were not loaded.
 */
data class Timeline(val rev: Long, val items: List<Item>, val commands: List<SlashCommand> = emptyList(), val earlier: Int = 0)

/** The outcome of applying a timeline event: the next timeline, or what to do instead. */
sealed interface Step {
    data class Next(val timeline: Timeline) : Step

    /** Already reflected in the timeline. */
    data object Stale : Step

    /** Events were missed: reload the timeline. */
    data object Gap : Step
}

fun Timeline.apply(ev: ItemsChanged): Step = position(ev.rev) ?: run {
    if (earlier > 0 && ev.removeCount > 0) return Step.Gap
    val removed = ev.removeList.toSet()
    val items = items.filterNot { it.id in removed }.toMutableList()
    for (item in ev.upsertList) {
        val i = items.indexOfFirst { it.id == item.id }
        when {
            i != -1 -> items[i] = item
            // Of a timeline without its earlier turns, an item it lacks that was
            // created before its first item is one of those turns and stays out.
            earlier > 0 && items.isNotEmpty() && compare(item.createTime, items[0].createTime) < 0 -> {}
            else -> items += item
        }
    }
    Step.Next(copy(rev = ev.rev, items = items))
}

fun Timeline.apply(ev: ItemDelta): Step = position(ev.rev)
    ?: Step.Next(copy(rev = ev.rev, items = items.map { if (it.id == ev.item) it.appended(ev.text) else it }))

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

/**
 * Maps each editable turn's first user message item id to its 1-based turn index.
 * Steered follow-up messages, watch-callback turns, and discussion rooms are excluded.
 */
fun editableUserTurns(items: List<Item>, earlier: Int, isDiscussion: Boolean): Map<String, Int> {
    if (isDiscussion) return emptyMap()
    val turnIndices = LinkedHashMap<String, Int>()
    val userSeen = HashSet<String>()
    val editable = HashMap<String, Int>()
    for (it in items) {
        if (it.parentToolId.isNotEmpty()) continue
        if (it.turn.isEmpty() && it.bodyCase == Item.BodyCase.NOTICE) continue
        val key = it.turn.ifEmpty { it.id }
        val turnIdx = turnIndices.getOrPut(key) { earlier + turnIndices.size + 1 }
        if (it.bodyCase == Item.BodyCase.USER && userSeen.add(key) && it.user.watchCallbacksCount == 0) {
            editable[it.id] = turnIdx
        }
    }
    return editable
}
