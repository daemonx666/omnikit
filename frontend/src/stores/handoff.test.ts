import { afterEach, it, expect, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";
import { sendToTool, hasComparison, takeComparison, stageComparison, takePendingInput, pendingInput } from "./handoff";
function routing() {
  const view = { render: () => null };
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: view },
      { path: "/tool/:id", component: view },
    ],
  });
}
afterEach(() => {
  vi.useRealTimers();
  pendingInput.value = null;
  takeComparison();
});
it("clears a cancelled handoff and consumes only its target once", async () => {
  const router = routing();
  await router.push("/");
  const detach = router.beforeResolve(() => false);
  expect(await sendToTool(router, "dev.json-format", "temporary")).toBe(false);
  expect(takePendingInput("dev.json-format")).toBeNull();
  detach();
  expect(await sendToTool(router, "dev.json-format", "value")).toBe(true);
  expect(takePendingInput("data.clean")).toBeNull();
  expect(takePendingInput("dev.json-format")).toBe("value");
  expect(takePendingInput("dev.json-format")).toBeNull();
  expect(await sendToTool(router, "dev.json-format", "second")).toBe(true);
  expect(takePendingInput("dev.json-format")).toBe("second");
});
it("ignores late cancellations after an identical handoff", async () => {
  const router = routing();
  await router.push("/");
  let release!: (v: false) => void;
  let waiting!: () => void;
  const start = new Promise<void>((r) => (waiting = r));
  const detach = router.beforeEach(
    () =>
      new Promise<false>((r) => {
        release = r;
        waiting();
      }),
  );
  const first = sendToTool(router, "text.diff", "same");
  await start;
  detach();
  expect(await sendToTool(router, "text.diff", "same")).toBe(true);
  release(false);
  expect(await first).toBe(false);
  expect(takePendingInput("text.diff")).toBe("same");
});
it("expires unused input and protects a fresh pair from a stale release", async () => {
  vi.useFakeTimers();
  const router = routing();
  await router.push("/");
  await sendToTool(router, "text.diff", "single");
  vi.advanceTimersByTime(15001);
  expect(takePendingInput("text.diff")).toBeNull();
  const stale = stageComparison("a", "b");
  stageComparison("c", "d");
  stale();
  expect(hasComparison()).toBe(true);
  expect(takeComparison()).toEqual({ left: "c", right: "d" });
  expect(takeComparison()).toBeNull();
});
