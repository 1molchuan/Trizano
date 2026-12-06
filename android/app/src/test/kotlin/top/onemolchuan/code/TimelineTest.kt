package top.onemolchuan.code

import com.google.protobuf.Timestamp
import trizano.node.v1.Item
import trizano.node.v1.ItemsChanged
import org.junit.Assert.assertEquals
import org.junit.Test
import top.onemolchuan.code.state.Step
import top.onemolchuan.code.state.Timeline
import top.onemolchuan.code.state.apply

class TimelineTest {
    private fun item(id: String, createdAt: Long): Item =
        Item.newBuilder().setId(id).setCreateTime(Timestamp.newBuilder().setSeconds(createdAt)).build()

    private fun Timeline.upsert(rev: Long, vararg items: Item): Timeline =
        (apply(ItemsChanged.newBuilder().setRev(rev).addAllUpsert(items.asList()).build()) as Step.Next).timeline

    /** A timeline of the last turns takes new items, and leaves out those of the turns it did not load. */
    @Test
    fun itemsOfEarlierTurnsStayOut() {
        val tail = Timeline(rev = 7, items = listOf(item("user-3", 300), item("text-3", 310)), earlier = 2)
        val next = tail.upsert(8, item("child-of-turn-1", 120), item("text-3", 310), item("end-3", 320))
        assertEquals(listOf("user-3", "text-3", "end-3"), next.items.map { it.id })
        assertEquals(2, next.earlier)
        assertEquals(8, next.rev)
    }

    @Test
    fun aWholeTimelineTakesEveryItem() {
        val whole = Timeline(rev = 7, items = listOf(item("user-3", 300)))
        assertEquals(listOf("user-3", "child-of-turn-1"), whole.upsert(8, item("child-of-turn-1", 120)).items.map { it.id })
    }

    @Test
    fun removeOnPartialTimelineIsAGap() {
        val tail = Timeline(rev = 7, items = listOf(item("user-3", 300), item("text-3", 310)), earlier = 2)
        val ev = ItemsChanged.newBuilder().setRev(8).addRemove("user-3").build()
        assertEquals(Step.Gap, tail.apply(ev))
    }
}
