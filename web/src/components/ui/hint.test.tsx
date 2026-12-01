import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { Hint, HintHost } from "./hint";

describe("Hint", () => {
  it("draws only its trigger: the one popup lives in the host, not beside every hint", () => {
    const html = renderToStaticMarkup(
      <HintHost>
        {Array.from({ length: 3 }, (_, i) => (
          <Hint key={i} label={`提示 ${i}`}>
            <button type="button">按钮 {i}</button>
          </Hint>
        ))}
      </HintHost>,
    );
    expect(html.match(/data-slot="tooltip-trigger"/g)).toHaveLength(3);
    expect(html).not.toContain("tooltip-popup");
    expect(html).not.toContain("提示 0");
  });

  it("leaves an element with nothing to say as it is", () => {
    expect(renderToStaticMarkup(<Hint label="">{<button type="button">按钮</button>}</Hint>)).toBe('<button type="button">按钮</button>');
  });
});
