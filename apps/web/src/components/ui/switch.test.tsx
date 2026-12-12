import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { Switch } from "./switch";

describe("Switch", () => {
  it("gives the off track a token fill that meets 3:1 in both themes", () => {
    const html = renderToString(<Switch aria-label="Âm thanh" />);
    expect(html).toContain("data-unchecked:bg-muted-foreground/75");
    expect(html).not.toContain("data-unchecked:bg-input");
  });
});
