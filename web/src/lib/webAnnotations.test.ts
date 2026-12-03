import { describe, expect, it } from "vitest";

import { formatWebAnnotationsForPrompt, type WebAnnotation } from "./webAnnotations";

describe("formatWebAnnotationsForPrompt", () => {
  it("formats element and region annotations with screenshots and omits body/html ancestors", () => {
    const items: WebAnnotation[] = [
      {
        id: "wa-1",
        tabName: "tabs/t1",
        url: "http://localhost:5733/settings",
        viewportWidth: 1280,
        viewportHeight: 800,
        dpr: 2,
        bounds: { x: 100, y: 200, width: 96, height: 36 },
        element: {
          tag: "button",
          text: "保存设置",
          selector: "#settings-modal > footer > button:nth-of-type(2)",
          component: "SettingsFooter",
          source: "src/components/SettingsModal.tsx:142",
        },
        ancestorSelector: "",
        items: [],
        comment: "按钮右边距太窄",
        attachment: { id: "att-1", name: "annotation.png", mimeType: "image/png", size: 1234 },
        includeScreenshot: true,
      },
      {
        id: "wa-2",
        tabName: "tabs/t1",
        url: "http://localhost:5733/settings",
        viewportWidth: 1280,
        viewportHeight: 800,
        dpr: 2,
        bounds: { x: 40, y: 80, width: 320, height: 180 },
        ancestorSelector: "div.pricing-card",
        items: [
          { tag: "h3", text: "Pro", selector: "h3", component: "", source: "" },
          { tag: "span", text: "$20", selector: "span", component: "", source: "" },
          { tag: "button", text: "升级", selector: "button", component: "", source: "" },
        ],
        comment: "垂直居中对齐一下",
        attachment: { id: "att-2", name: "annotation.png", mimeType: "image/png", size: 2345 },
        includeScreenshot: true,
      },
      {
        id: "wa-3",
        tabName: "tabs/t1",
        url: "http://localhost:5733/settings",
        viewportWidth: 1280,
        viewportHeight: 800,
        dpr: 2,
        bounds: { x: 10, y: 10, width: 200, height: 100 },
        ancestorSelector: "body",
        items: [{ tag: "h1", text: "标题", selector: "h1", component: "", source: "" }],
        comment: "字号偏大",
        includeScreenshot: false,
      },
    ];

    const res = formatWebAnnotationsForPrompt(items, "请按上面修改");

    expect(res.attachments.map((a) => a.id)).toEqual(["att-1", "att-2"]);
    expect(res.text).toBe(
      [
        "[网页批注] http://localhost:5733/settings (1280×800@2x)",
        "",
        '#1 <button> "保存设置"（见附图 #1）',
        "- 源码：src/components/SettingsModal.tsx:142 (SettingsFooter)",
        "- 选择器：#settings-modal > footer > button:nth-of-type(2)",
        "- 意见：按钮右边距太窄",
        "",
        "#2 [框选区域 320×180]（见附图 #2）",
        '- 命中：div.pricing-card（h3 "Pro"、span "$20"、button "升级"）',
        "- 意见：垂直居中对齐一下",
        "",
        "#3 [框选区域 200×100]",
        '- 命中：h1 "标题"',
        "- 意见：字号偏大",
        "",
        "请按上面修改",
      ].join("\n"),
    );
  });
});
