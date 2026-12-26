import { effectScope } from "vue";
import { expect, describe, it } from "vitest";
import { question, reply, useConfirmation } from "./confirmation";

describe("Confirmation windows", () => {
  it("requires an explicit reply and never transfers approval between operations", async () => {
    const scope = effectScope();
    const ask = scope.run(() => useConfirmation())!;
    const first = ask("Discard unsaved changes?", "Discard", true);
    const key = question.value!.key;
    expect(question.value?.destructive).toBe(true);
    expect(await ask("A different request")).toBe(false);
    reply(key, false);
    expect(await first).toBe(false);
    const second = ask("Proceed?");
    reply(key, true);
    expect(question.value?.key).not.toBe(key);
    reply(question.value!.key, true);
    expect(await second).toBe(true);
    scope.stop();
  });
  it("fails closed when the requesting page unmounts", async () => {
    const scope = effectScope();
    const ask = scope.run(() => useConfirmation())!;
    const answer = ask("Use an external service?");
    scope.stop();
    expect(await answer).toBe(false);
    expect(question.value).toBeUndefined();
    expect(await ask("late response")).toBe(false);
  });
});
