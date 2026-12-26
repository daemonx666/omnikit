import { getCurrentInstance, inject, type ComputedRef, onBeforeUnmount, type InjectionKey } from "vue";

export interface WorkingDocument {
  hasWork?: () => boolean;
  label?: () => string;
  edited?: boolean;
  incoming?: boolean;
}
export const workingDocument: InjectionKey<WorkingDocument> = Symbol("working-document");

// Read lazily when leaving an editor. Never copy document contents into
// navigation history, analytics, preferences or another editor's state.
export function useWorkingDocument(hasWork: () => boolean, label?: () => string) {
  const state = inject(workingDocument, undefined);
  if (!state) return;
  state.hasWork = hasWork;
  state.label = label;
  onBeforeUnmount(() => {
    if (state.hasWork !== hasWork) return;
    state.hasWork = undefined;
    state.label = undefined;
  });
}

export const activeEditorKey: InjectionKey<ComputedRef<boolean>> = Symbol("active-editor");

// Wails targets the visible element by id. A retained sibling still needs
// unique ids for its own label references, but must not be a drop target.
export function useEditorId() {
  const active = inject(activeEditorKey, undefined);
  const uid = getCurrentInstance()?.uid ?? "standalone";
  return (id: string) => (active && !active.value ? id + "-background-" + uid : id);
}
