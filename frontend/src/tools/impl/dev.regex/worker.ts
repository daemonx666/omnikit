import { runMatches, type MatchRequest, type MatchResponse } from "./matcher";

self.onmessage = (e: MessageEvent<{ id: number } & MatchRequest>) => {
  const { id, ...req } = e.data;
  let res: MatchResponse;
  try {
    res = runMatches(req);
  } catch (err) {
    res = { ok: false, error: err instanceof Error ? err.message : String(err) };
  }
  (self as unknown as Worker).postMessage({ id, res });
};
