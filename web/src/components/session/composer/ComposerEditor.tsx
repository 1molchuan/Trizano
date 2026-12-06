import { Extension, Node } from "@tiptap/core";
import Document from "@tiptap/extension-document";
import Paragraph from "@tiptap/extension-paragraph";
import Text from "@tiptap/extension-text";
import { Placeholder, UndoRedo } from "@tiptap/extensions";
import { Slice } from "@tiptap/pm/model";
import { EditorContent, NodeViewWrapper, ReactNodeViewRenderer, useEditor, type ReactNodeViewProps } from "@tiptap/react";
import { useEffect, useImperativeHandle, useLayoutEffect, useRef, type Ref } from "react";

import { DelegationBadge, DelegationText } from "~/components/session/DelegationBadge";
import { docToRaw, rawToDoc, rawToPos, TOKEN_NODE } from "~/lib/composerDoc";
import { parseDelegationSegments, type DelegationToken } from "~/lib/delegationTokens";
import { isComposing } from "~/lib/utils";

export interface ComposerEditorHandle {
  /** Focuses the input, putting the caret at the raw text offset caret when given. */
  focus(caret?: number): void;
  hasFocus(): boolean;
}

const INPUT_CLASS = "max-h-52 min-h-[calc(2lh)] overflow-y-auto whitespace-pre-wrap break-words text-[15px] leading-[21px] outline-none";

function TokenView({ node }: ReactNodeViewProps) {
  const token = parseDelegationSegments(node.attrs.raw as string)[0] as DelegationToken;
  return (
    <NodeViewWrapper as="span" contentEditable={false}>
      <DelegationBadge token={token} />
    </NodeViewWrapper>
  );
}

const Token = Node.create({
  name: TOKEN_NODE,
  group: "inline",
  inline: true,
  atom: true,
  // Arrow keys step over a badge, as over one character, rather than select it for the next key to replace.
  selectable: false,
  addAttributes: () => ({ raw: { default: "" } }),
  renderHTML: ({ node }) => ["span", { "data-raw": node.attrs.raw }],
  renderText: ({ node }) => node.attrs.raw as string,
  addNodeView: () => ReactNodeViewRenderer(TokenView, { as: "span" }),
});

/** Shift+Enter always breaks the line; Enter does unless it sends. */
const LineBreak = Extension.create({
  name: "lineBreak",
  addKeyboardShortcuts() {
    return { "Shift-Enter": () => this.editor.commands.splitBlock() };
  },
});

/**
 * The composer's input: plain text whose delegation and session links show as
 * badges. text, the raw markdown, stays the only truth; the editor reports
 * every change of it with the caret as an offset into it. onKeyDown gets the
 * keys first and returns whether it took the key.
 */
export function ComposerEditor({
  ref,
  text,
  placeholder,
  disabled,
  onChange,
  onCaret,
  onKeyDown,
  onPaste,
}: {
  ref: Ref<ComposerEditorHandle | null>;
  text: string;
  placeholder: string;
  disabled?: boolean;
  onChange: (text: string, caret: number) => void;
  onCaret: (caret: number) => void;
  onKeyDown: (e: KeyboardEvent) => boolean;
  onPaste: (data: DataTransfer) => void;
}) {
  const latest = useRef({ placeholder, onChange, onCaret, onKeyDown, onPaste });
  latest.current = { placeholder, onChange, onCaret, onKeyDown, onPaste };
  // The text the editor last reported: a text prop other than it was set from outside.
  const emitted = useRef(text);

  const editor = useEditor({
    immediatelyRender: false,
    extensions: [Document, Paragraph, Text, UndoRedo, Token, LineBreak, Placeholder.configure({ placeholder: () => latest.current.placeholder })],
    content: rawToDoc(text),
    editable: !disabled,
    coreExtensionOptions: { clipboardTextSerializer: { blockSeparator: "\n" } },
    editorProps: {
      attributes: { class: INPUT_CLASS, role: "textbox", "aria-multiline": "true", "data-composer-input": "" },
      handleKeyDown: (view, e) => !view.composing && !isComposing(e) && latest.current.onKeyDown(e),
      // Pasted text is plain text, its links turned into badges; files go to onPaste.
      handlePaste: (view, e) => {
        const data = e.clipboardData!;
        latest.current.onPaste(data);
        const plain = data.getData("text/plain").replace(/\r\n?/g, "\n");
        if (plain) {
          const doc = view.state.schema.nodeFromJSON(rawToDoc(plain));
          view.dispatch(view.state.tr.replaceSelection(new Slice(doc.content, 1, 1)).scrollIntoView());
        }
        return true;
      },
      // Files and session or file references dropped in are Composer's to take, not text to insert.
      handleDrop: (_view, e) => e.dataTransfer!.types.some((t) => t === "Files" || t.startsWith("application/x-trizano-")),
    },
    onUpdate: ({ editor }) => {
      const raw = docToRaw(editor.state.doc, editor.state.selection.head);
      emitted.current = raw.text;
      latest.current.onChange(raw.text, raw.caret);
    },
    onSelectionUpdate: ({ editor }) => latest.current.onCaret(docToRaw(editor.state.doc, editor.state.selection.head).caret),
  });

  useLayoutEffect(() => {
    if (!editor || text === emitted.current) return;
    emitted.current = text;
    editor.commands.setContent(rawToDoc(text), { emitUpdate: false });
  }, [editor, text]);

  useEffect(() => {
    editor?.setEditable(!disabled);
  }, [editor, disabled]);

  useImperativeHandle<ComposerEditorHandle | null, ComposerEditorHandle | null>(
    ref,
    () =>
      editor && {
        focus: (caret) => {
          if (caret === undefined) editor.commands.focus();
          else editor.chain().focus().setTextSelection(rawToPos(editor.state.doc, caret)).run();
        },
        hasFocus: () => editor.isFocused,
      },
    [editor],
  );

  // Until the editor mounts (and when rendered on the server) the text shows as it will in it.
  if (!editor) {
    return (
      <div className={INPUT_CLASS} data-composer-input>
        {text ? <DelegationText text={text} /> : <span className="text-placeholder">{placeholder}</span>}
      </div>
    );
  }
  return <EditorContent editor={editor} />;
}
