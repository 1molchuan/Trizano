import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { Markdown, parseLocalLinkHref, splitSettledBlocks } from "./Markdown";

describe("Markdown", () => {
  it("wraps fenced code with a language header and copy button", () => {
    const html = renderToStaticMarkup(<Markdown text={"```go\nfmt.Println(1)\n```"} />);
    expect(html).toContain('class="chat-markdown-codeblock"');
    expect(html).toContain(">go</span>");
    expect(html).toContain('aria-label="复制代码"');
    expect(html).toContain('<pre class="code-surface"><code class="shiki language-go">fmt.Println(1)</code></pre>');
  });

  it("escapes code until it is highlighted", () => {
    const html = renderToStaticMarkup(<Markdown text={"```html\n<b>&</b>\n```"} />);
    expect(html).toContain("&lt;b&gt;&amp;&lt;/b&gt;");
  });

  it("leaves inline code alone", () => {
    const html = renderToStaticMarkup(<Markdown text="run `ls`" />);
    expect(html).not.toContain("chat-markdown-codeblock");
    expect(html).toContain("<code>ls</code>");
  });

  it("renders LaTeX math with KaTeX", () => {
    const html = renderToStaticMarkup(<Markdown text="Energy: $E = mc^2$" />);
    expect(html).toContain("katex");
  });

  it("renders mermaid blocks with preview/source toggle", () => {
    const html = renderToStaticMarkup(<Markdown text={"```mermaid\ngraph TD\n  A-->B\n```"} />);
    expect(html).toContain(">mermaid</span>");
    expect(html).toContain('aria-label="查看源码"');
  });

  it("shows run-in-terminal button for shell code blocks when onRunCommand is provided", () => {
    const html = renderToStaticMarkup(<Markdown text={"```bash\ngo test ./...\n```"} onRunCommand={() => undefined} />);
    expect(html).toContain('aria-label="在终端运行"');
  });

  it("linkifies workspace file:line inline code when onOpenFile is provided", () => {
    const html = renderToStaticMarkup(<Markdown text="See `src/app.ts:42` and `ls`" onOpenFile={() => undefined} />);
    expect(html).toContain('title="打开 src/app.ts 第 42 行"');
    expect(html).toContain("<code>ls</code>");
  });

  it("splits settled blocks without splitting inside fenced code blocks", () => {
    const blocks = splitSettledBlocks("First paragraph\n\n```ts\nconst a = 1;\n\nconst b = 2;\n```\n\nLast");
    expect(blocks).toEqual(["First paragraph", "```ts\nconst a = 1;\n\nconst b = 2;\n```", "Last"]);
  });

  it("preserves file:// image links and resolves them to node media preview URLs", () => {
    const md = "- 源文件：[trizano_icon_modern_v2_1795943547118.jpg](file:///root/.gemini/antigravity/brain/abc/trizano_icon_modern_v2_1795943547118.jpg)";
    const html = renderToStaticMarkup(
      <Markdown
        text={md}
        resolveMediaUrl={(p) => `/nodes/local/media?path=${encodeURIComponent(p)}`}
      />,
    );
    expect(html).toContain('title="点击预览图片"');
    expect(html).toContain("/nodes/local/media?path=%2Froot%2F.gemini%2Fantigravity%2Fbrain%2Fabc%2Ftrizano_icon_modern_v2_1795943547118.jpg");
  });

  it("parses file:// URLs with line anchors, percent-encoding, and Windows drive paths", () => {
    expect(parseLocalLinkHref("file:///Users/a/my%20app/main.go#L12-L30")).toEqual({
      path: "/Users/a/my app/main.go",
      line: 12,
    });
    expect(parseLocalLinkHref("file:///C:/Users/24300/Desktop/trizano-icon.jpg")).toEqual({
      path: "C:/Users/24300/Desktop/trizano-icon.jpg",
      line: undefined,
    });
    expect(parseLocalLinkHref("https://example.com/a.png")).toBeNull();
  });

  it("resolves inline file:// markdown images through resolveMediaUrl", () => {
    const html = renderToStaticMarkup(
      <Markdown
        text="![Trizano](file:///tmp/trizano.png)"
        resolveMediaUrl={(p) => `/nodes/local/media?path=${encodeURIComponent(p)}`}
      />,
    );
    expect(html).toContain('src="/nodes/local/media?path=%2Ftmp%2Ftrizano.png"');
    expect(html).toContain('title="点击放大预览"');
  });
});
