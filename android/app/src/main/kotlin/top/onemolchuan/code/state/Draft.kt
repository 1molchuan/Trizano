package top.onemolchuan.code.state

import androidx.compose.ui.graphics.ImageBitmap
import trizano.node.v1.Attachment
import trizano.node.v1.UserMessage
import top.onemolchuan.code.net.UploadedAttachment
import java.util.concurrent.atomic.AtomicLong

private val nextDraftKey = AtomicLong(1L)

fun newDraftAttachmentKey(): Long = nextDraftKey.getAndIncrement()

data class DraftAttachment(
    val key: Long,
    val name: String,
    val mimeType: String = "",
    val size: Long = 0L,
    val uploaded: UploadedAttachment? = null,
    val preview: ImageBitmap? = null,
)

data class EditDraft(
    val item: String,
    val turnIndex: Int,
    val savedText: String,
    val savedAttachments: List<DraftAttachment>,
)

data class ComposerDraft(
    val text: String = "",
    val attachments: List<DraftAttachment> = emptyList(),
    val edit: EditDraft? = null,
)

fun Attachment.toDraftAttachment(): DraftAttachment = DraftAttachment(
    key = newDraftAttachmentKey(),
    name = name,
    mimeType = mimeType,
    size = size,
    uploaded = UploadedAttachment(id = id, name = name, mimeType = mimeType, size = size),
)

/**
 * Enters edit mode for [itemId] at 1-based [turnIndex]. Only the transition out
 * of normal mode snapshots the unsent draft into saved; switching to another
 * message while already editing keeps the original saved draft intact.
 */
fun ComposerDraft.beginEdit(itemId: String, turnIndex: Int, user: UserMessage): ComposerDraft = ComposerDraft(
    text = user.text,
    attachments = user.attachmentsList.map { it.toDraftAttachment() },
    edit = EditDraft(
        item = itemId,
        turnIndex = turnIndex,
        savedText = edit?.savedText ?: text,
        savedAttachments = edit?.savedAttachments ?: attachments,
    ),
)

/** Leaves edit mode and restores the unsent draft captured before editing started. */
fun ComposerDraft.exitEdit(): ComposerDraft {
    val e = edit ?: return this
    return ComposerDraft(text = e.savedText, attachments = e.savedAttachments)
}

/** Prepends a turn withdrawn on stop ahead of whatever the user has already typed. */
fun ComposerDraft.prependWithdrawn(user: UserMessage): ComposerDraft {
    val mergedText = when {
        user.text.isEmpty() -> text
        text.isEmpty() -> user.text
        else -> "${user.text}\n$text"
    }
    return copy(
        text = mergedText,
        attachments = user.attachmentsList.map { it.toDraftAttachment() } + attachments,
    )
}
