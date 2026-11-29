import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { Markdown } from "./Markdown";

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
});
