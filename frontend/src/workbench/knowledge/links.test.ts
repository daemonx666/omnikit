import { describe, expect, it } from "vitest";
import { httpsURL, wikiTitles } from "./links";
describe("knowledge links", () => {
  it("accepts HTTPS without embedded credentials only", () => {
    expect(httpsURL("https://example.com/path")).toBe("https://example.com/path");
    for (const url of ["http://example.com", "file:///tmp/a", "javascript:alert(1)", "https://user:pass@example.com"])
      expect(httpsURL(url)).toBeNull();
  });
  it("extracts trimmed wiki titles without treating line breaks as links", () => {
    expect(wikiTitles("See [[ Alpha ]] and [[Beta]]\n[[not\na link]]")).toEqual(["Alpha", "Beta"]);
  });
});
