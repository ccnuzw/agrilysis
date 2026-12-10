import { describe, expect, it } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";

import { Switch } from "@/components/ui/switch";

describe("Switch", () => {
  it("渲染为可访问的开关并保留开启状态", () => {
    const html = renderToStaticMarkup(
      <Switch checked label="启用供应商" onCheckedChange={() => undefined} />,
    );
    expect(html).toContain('role="switch"');
    expect(html).toContain('aria-checked="true"');
    expect(html).toContain('aria-label="启用供应商"');
  });

  it("停用态与禁用态都保留在 DOM 上", () => {
    const html = renderToStaticMarkup(
      <Switch checked={false} disabled label="停用供应商" onCheckedChange={() => undefined} />,
    );
    expect(html).toContain('aria-checked="false"');
    expect(html).toContain("disabled");
  });
});
