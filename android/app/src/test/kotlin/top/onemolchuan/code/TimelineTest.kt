package top.onemolchuan.code

import com.google.protobuf.Timestamp
import trizano.node.v1.Item
import trizano.node.v1.ItemsChanged
import trizano.node.v1.fileChange
import trizano.node.v1.fileChangesDetail
import trizano.node.v1.toolCall
import org.junit.Assert.assertEquals
import org.junit.Test
import top.onemolchuan.code.state.Step
import top.onemolchuan.code.state.Timeline
import top.onemolchuan.code.state.apply
import top.onemolchuan.code.ui.DETAIL_OUTPUT_MAX_CHARS
import top.onemolchuan.code.ui.ToolDetailLoad
import top.onemolchuan.code.ui.ToolDiffView
import top.onemolchuan.code.ui.ToolOutputView
import top.onemolchuan.code.ui.resolveToolDetailView
import top.onemolchuan.code.ui.sumToolDiffStats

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

    @Test
    fun sumToolDiffStatsUsesProtoAdditionsAndDeletions() {
        val tool = toolCall {
            fileChanges = fileChangesDetail {
                changes += fileChange {
                    path = "big.kt"
                    unifiedDiff = ""
                    diffBytes = 24_576L
                    additions = 420
                    deletions = 15
                }
                changes += fileChange {
                    path = "small.kt"
                    unifiedDiff = "@@ -1,1 +1,2 @@\n-old\n+new\n+more"
                    additions = 2
                    deletions = 1
                }
            }
        }
        assertEquals(422 to 16, sumToolDiffStats(listOf(tool)))
    }

    @Test
    fun resolveToolDetailViewHandlesAllFourStates() {
        val longFullOutput = "x".repeat(DETAIL_OUTPUT_MAX_CHARS + 50) + "END"
        val completeTool = toolCall {
            output = longFullOutput
            fileChanges = fileChangesDetail {
                changes += fileChange {
                    path = "a.kt"
                    unifiedDiff = "+ok"
                }
            }
        }
        val completeView = resolveToolDetailView(completeTool, ToolDetailLoad.Idle)
        assertEquals(ToolOutputView.Full(longFullOutput.takeLast(DETAIL_OUTPUT_MAX_CHARS)), completeView.output)
        assertEquals(listOf(ToolDiffView.Full("+ok")), completeView.diffs.map { it.second })

        val briefTool = toolCall {
            output = "HEAD"
            outputTail = "TAIL"
            outputTotalBytes = 10_000L
            fileChanges = fileChangesDetail {
                changes += fileChange {
                    path = "big.kt"
                    diffBytes = 20_000L
                }
            }
        }
        val loadingView = resolveToolDetailView(briefTool, ToolDetailLoad.Loading)
        assertEquals(
            ToolOutputView.Brief(head = "HEAD", tail = "TAIL", omittedBytes = 9_992L, loading = true, error = null),
            loadingView.output,
        )
        assertEquals(
            listOf(ToolDiffView.Pending(diffBytes = 20_000L, loading = true, error = null)),
            loadingView.diffs.map { it.second },
        )

        val hydratedOutput = "a".repeat(DETAIL_OUTPUT_MAX_CHARS + 10) + "DONE"
        val hydratedTool = toolCall {
            output = hydratedOutput
            fileChanges = fileChangesDetail {
                changes += fileChange {
                    path = "big.kt"
                    unifiedDiff = "+full diff"
                }
            }
        }
        val loadedView = resolveToolDetailView(briefTool, ToolDetailLoad.Loaded(hydratedTool))
        assertEquals(ToolOutputView.Full(hydratedOutput.takeLast(DETAIL_OUTPUT_MAX_CHARS)), loadedView.output)
        assertEquals(listOf(ToolDiffView.Full("+full diff")), loadedView.diffs.map { it.second })

        val failedView = resolveToolDetailView(briefTool, ToolDetailLoad.Failed("网络断开"))
        assertEquals(
            ToolOutputView.Brief(head = "HEAD", tail = "TAIL", omittedBytes = 9_992L, loading = false, error = "网络断开"),
            failedView.output,
        )
        assertEquals(
            listOf(ToolDiffView.Pending(diffBytes = 20_000L, loading = false, error = "网络断开")),
            failedView.diffs.map { it.second },
        )
    }
}
