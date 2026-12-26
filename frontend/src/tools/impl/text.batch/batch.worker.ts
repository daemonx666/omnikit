import { BatchError, processBatch, type BatchOptions } from "./logic";
self.onmessage = (event: MessageEvent<{ source: string; options: BatchOptions }>) => {
  try {
    self.postMessage({ result: processBatch(event.data.source, event.data.options) });
  } catch (error) {
    self.postMessage({ error: error instanceof BatchError ? error.code : "failed" });
  }
};
