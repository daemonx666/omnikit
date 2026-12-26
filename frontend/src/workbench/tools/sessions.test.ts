import { it, expect } from "vitest";
import { canRetain, selectEditor, leavePlan, restoreEditor, sessionLimit } from "./sessions";
import { TOOLS } from "../../tools/manifests";
it("retains only selected local editors", () => {
  for (const tool of TOOLS.filter((t) => canRetain(t.id))) {
    expect(tool.network).not.toBe(true);
    expect(tool.runtime).toBe("web");
  }
  expect(canRetain("text.diff")).toBe(true);
  expect(canRetain("security.totp")).toBe(false);
  expect(canRetain("ai.chat")).toBe(false);
  expect(canRetain("video.screen-recorder")).toBe(false);
});
it("resumes the chosen tab without overwriting it with a file or a handoff", () => {
  const a = { id: "text.diff", key: 1 },
    b = { id: "text.diff", key: 2 };
  expect(selectEditor([a, b], "text.diff", "2", false)).toBe(b);
  expect(selectEditor([a, b], "text.diff", "", false)).toBe(a);
  expect(selectEditor([a, b], "text.diff", "2", true)).toBeUndefined();
  expect(selectEditor([a, b], "dev.cron", "1", false)).toBeUndefined();
});

it("keeps only active local work and never evicts an existing editor", () => {
  const draft = { id: "text.diff", key: 10, hasWork: () => true };
  const kept = Array.from({ length: sessionLimit }, (_, key) => ({ id: "dev.json-format", key }));
  expect(leavePlan(draft, [], true)).toBe("keep");
  expect(leavePlan({ ...draft, hasWork: () => false, edited: true }, [], true)).toBe("release");
  expect(leavePlan({ id: "file.folder-diff", key: 12, incoming: true }, [], true)).toBe("keep");
  expect(leavePlan({ id: "security.totp", key: 12, edited: true }, [], true)).toBe("release");
  expect(leavePlan(draft, [draft], true)).toBe("release");
  expect(leavePlan(draft, kept, true)).toBe("ask");
  expect(leavePlan(draft, kept, false)).toBe("release");
  expect(restoreEditor(kept, draft, 2)).toBe(kept);
});
it("restores the exact editor instance at its original position without duplicating it", () => {
  const a = { id: "text.diff", key: 1 },
    b = { id: "text.diff", key: 2 },
    c = { id: "dev.cron", key: 3 };
  const restored = restoreEditor([a, c], b, 1);
  expect(restored).toEqual([a, b, c]);
  expect(restored[1]).toBe(b);
  expect(restoreEditor(restored, b, 0)).toBe(restored);
});
