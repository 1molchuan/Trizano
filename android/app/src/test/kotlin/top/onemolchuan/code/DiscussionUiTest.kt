package top.onemolchuan.code

import molchuan.node.v1.Agent
import molchuan.node.v1.DiscussionEntry
import molchuan.node.v1.DiscussionEntryKind
import molchuan.node.v1.DiscussionProgress
import molchuan.node.v1.Item
import molchuan.node.v1.ParticipantProgress
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import top.onemolchuan.code.ui.TimelineEntry
import top.onemolchuan.code.ui.agentProductName
import top.onemolchuan.code.ui.agentShortName
import top.onemolchuan.code.ui.applyMentionCompletion
import top.onemolchuan.code.ui.defaultDiscussionChairId
import top.onemolchuan.code.ui.defaultDiscussionParticipants
import top.onemolchuan.code.ui.discussionPresetMeta
import top.onemolchuan.code.ui.discussionRoleLabel
import top.onemolchuan.code.ui.groupTimelineEntries
import top.onemolchuan.code.ui.mentionQueryOf

class DiscussionUiTest {
    @Test
    fun discussionBrandAndPresets() {
        assertEquals("讨论室", agentProductName("discussion"))
        assertEquals("讨论室", agentShortName("discussion"))
        assertEquals("圆桌会诊", discussionPresetMeta("committee").title)
        assertEquals("正反辩论", discussionPresetMeta("oxford").title)
        assertEquals("方案评审", discussionPresetMeta("review").title)
        assertEquals("裁判", discussionRoleLabel("oxford", "judge"))
        assertEquals("主讲人", discussionRoleLabel("review", "author"))
    }

    @Test
    fun mentionQueryAndCompletion() {
        assertEquals("", mentionQueryOf("@"))
        assertEquals("Cla", mentionQueryOf("请 @Cla"))
        assertEquals("codex", mentionQueryOf("请＠codex"))
        assertNull(mentionQueryOf("foo@bar.com"))
        assertNull(mentionQueryOf("普通文本"))
        assertNull(mentionQueryOf("@Claude 已经结束了"))

        assertEquals("请 @Claude ", applyMentionCompletion("请 @Cla", "Claude"))
        assertEquals("@Codex ", applyMentionCompletion("@co", "Codex"))
    }

    @Test
    fun defaultParticipantsAndChairSelection() {
        val agents = listOf(
            Agent.newBuilder().setId("claude").setTitle("Claude Code").setDefaultModel("sonnet").build(),
            Agent.newBuilder().setId("codex").setTitle("Codex").setDefaultModel("gpt-5").build(),
            Agent.newBuilder().setId("opencode").setTitle("OpenCode").setDefaultModel("big-pickle").build(),
        )

        val oxford = defaultDiscussionParticipants("oxford", agents)
        assertEquals(listOf("pro", "con", "judge"), oxford.map { it.role })
        assertEquals("p3", defaultDiscussionChairId("oxford", oxford))

        val review = defaultDiscussionParticipants("review", agents)
        assertEquals(listOf("author", "reviewer", "reviewer"), review.map { it.role })
        assertEquals("p1", defaultDiscussionChairId("review", review))

        val committee = defaultDiscussionParticipants("committee", agents)
        assertEquals(3, committee.size)
        assertEquals("p1", defaultDiscussionChairId("committee", committee))
    }

    @Test
    fun timelineGroupsDiscussionItemsAsSingleEntries() {
        val progress = Item.newBuilder()
            .setId("prog-1")
            .setDiscussionProgress(
                DiscussionProgress.newBuilder()
                    .setRound(1)
                    .setPhaseName("独立盲答")
                    .addParticipants(
                        ParticipantProgress.newBuilder()
                            .setParticipantId("p1")
                            .setParticipantName("Claude")
                            .setAgent("claude")
                            .setState("done"),
                    ),
            )
            .build()
        val entry = Item.newBuilder()
            .setId("entry-1")
            .setDiscussion(
                DiscussionEntry.newBuilder()
                    .setParticipantId("p1")
                    .setParticipantName("Claude")
                    .setAgent("claude")
                    .setRole("member")
                    .setRound(1)
                    .setKind(DiscussionEntryKind.DISCUSSION_ENTRY_KIND_BLIND)
                    .setText("建议采用方案 A")
                    .setStance("方案A")
                    .setConfidence("high"),
            )
            .build()

        val grouped = groupTimelineEntries(listOf(progress, entry))
        assertEquals(2, grouped.size)
        assertTrue(grouped[0] is TimelineEntry.Single)
        assertTrue(grouped[1] is TimelineEntry.Single)
        assertEquals("prog-1", (grouped[0] as TimelineEntry.Single).item.id)
        assertEquals("entry-1", (grouped[1] as TimelineEntry.Single).item.id)
    }
}
