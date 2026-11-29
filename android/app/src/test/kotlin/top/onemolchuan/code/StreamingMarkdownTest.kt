package top.onemolchuan.code

import molchuan.node.v1.item
import molchuan.node.v1.skill
import molchuan.node.v1.slashCommand
import molchuan.node.v1.toolCall
import molchuan.node.v1.userMessage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import top.onemolchuan.code.ui.MdSegment
import top.onemolchuan.code.ui.TimelineEntry
import top.onemolchuan.code.ui.closeOpenMarkup
import top.onemolchuan.code.ui.groupTimelineEntries
import top.onemolchuan.code.ui.mergeSlashMenuItems
import top.onemolchuan.code.ui.safeCut
import top.onemolchuan.code.ui.settledLength
import top.onemolchuan.code.ui.slashQueryOf
import top.onemolchuan.code.ui.splitMarkdownSegments

class StreamingMarkdownTest {
    @Test
    fun safeCutAvoidsSplittingSurrogatePairs() {
        val s = "hi \uD83D\uDE80 ok"
        // Index 4 sits between high surrogate (3) and low surrogate (4).
        assertEquals(5, safeCut(s, 4))
        assertEquals(3, safeCut(s, 3))
    }

    @Test
    fun settledLengthSkipsBlankLinesInsideFences() {
        val md = "Intro\n\n```kotlin\nval a = 1\n\nval b = 2\n```\n\nTrailing"
        val cut = settledLength(md)
        assertEquals("Intro\n\n```kotlin\nval a = 1\n\nval b = 2\n```\n\n", md.substring(0, cut))
    }

    @Test
    fun closeOpenMarkupClosesUnterminatedFenceAndInlineMarkers() {
        assertEquals("```go\nfmt.Println()\n```", closeOpenMarkup("```go\nfmt.Println()"))
        assertEquals("hello **bold**", closeOpenMarkup("hello **bold"))
        assertEquals("run `cmd`", closeOpenMarkup("run `cmd"))
    }

    @Test
    fun splitMarkdownSegmentsParsesCodeBlocksAndTables() {
        val md = """
            Intro text

            ```bash
            echo hi
            ```

            | Name | Value |
            | --- | --- |
            | cpu | 12% |
            | mem | 40% |
        """.trimIndent()
        val segs = splitMarkdownSegments(md)
        assertEquals(3, segs.size)
        assertTrue(segs[0] is MdSegment.Prose)
        assertEquals(MdSegment.Code("bash", "echo hi"), segs[1])
        val table = segs[2] as MdSegment.Table
        assertEquals(listOf("Name", "Value"), table.headers)
        assertEquals(2, table.rows.size)
    }

    @Test
    fun groupTimelineEntriesFoldsConsecutiveTools() {
        val items = listOf(
            item { id = "u1"; user = userMessage { text = "hi" } },
            item { id = "t1"; tool = toolCall { name = "bash" } },
            item { id = "t2"; tool = toolCall { name = "read" } },
            item { id = "u2"; user = userMessage { text = "next" } },
        )
        val grouped = groupTimelineEntries(items)
        assertEquals(3, grouped.size)
        assertTrue(grouped[0] is TimelineEntry.Single)
        val tools = grouped[1] as TimelineEntry.Tools
        assertEquals(2, tools.items.size)
        assertTrue(grouped[2] is TimelineEntry.Single)
    }

    @Test
    fun slashQueryAndSkillMergeDeduplicate() {
        assertEquals("rev", slashQueryOf("/rev"))
        assertEquals("", slashQueryOf("/"))
        assertNull(slashQueryOf("/rev arg"))
        assertNull(slashQueryOf("hello"))

        val merged = mergeSlashMenuItems(
            sessionCommands = listOf(slashCommand { name = "compact"; description = "Compact" }),
            agentCommands = listOf(slashCommand { name = "compact"; description = "Dup" }),
            skills = listOf(
                skill { name = "compact"; description = "Skill dup" },
                skill { name = "deploy"; description = "Deploy app"; source = "workspace" },
            ),
        )
        assertEquals(2, merged.size)
        assertEquals("compact", merged[0].name)
        assertEquals("deploy", merged[1].name)
        assertTrue(merged[1].description.contains("[工作区 Skill]"))
    }
}
