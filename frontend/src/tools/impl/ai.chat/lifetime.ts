/** Per-component async ownership. Closures survive awaits but lose permission to
 * publish after a newer request in their lane, explicit invalidation or unmount.
 * Instances share no state, so an old conversation cannot affect a replacement.
 */
export function createChatLifetime() {
  let disposed = false;
  const revisions = new Map<string, number>();
  const invalidate = (lane: string) => revisions.set(lane, (revisions.get(lane) ?? 0) + 1);
  return {
    active: () => !disposed,
    invalidate,
    request(lane: string) {
      invalidate(lane);
      const revision = revisions.get(lane);
      return () => !disposed && revisions.get(lane) === revision;
    },
    dispose() {
      disposed = true;
      revisions.clear();
    },
  };
}
