// Thin client for the Go DocQA service (internal/tools/docqa).
import { isInApp } from "../../../stores/settings";
import * as Svc from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/docqa/service";
import type { Collection, FileEntry, IndexStatus, SearchResult } from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/docqa/models";
import type { ModelRef } from "../../toolkit/ai";

export type { Collection, FileEntry, IndexStatus, SearchResult };

export const listCollections = async (): Promise<Collection[]> => (isInApp() ? ((await Svc.DocQAList()) ?? []) : []);
export const createCollection = (name: string) => Svc.DocQACreate(name);
export const deleteCollection = (id: string) => Svc.DocQADelete(id);
export const addPaths = (id: string, paths: string[]) => Svc.DocQAAddPaths(id, paths);
export const removeSource = (id: string, path: string) => Svc.DocQARemoveSource(id, path);
export const startIndex = (id: string, force = false) => Svc.DocQAIndex(id, force);
export const cancelIndex = (id: string) => Svc.DocQACancel(id);
export const indexStatus = (id: string) => Svc.DocQAStatus(id);
export const listFiles = async (id: string): Promise<FileEntry[]> => (await Svc.DocQAFiles(id)) ?? [];
export const setEmbedding = (id: string, ref: ModelRef) => Svc.DocQASetEmbedding(id, ref);
export const supportedExts = async (): Promise<string[]> => (await Svc.DocQAExts()) ?? [];
export const search = (id: string, query: string, k: number, useEmbedding: boolean) => Svc.DocQASearch(id, query, k, useEmbedding);

/** A readable message for an error from the service. */
export function errorMessage(e: unknown): string {
  return String((e as Error)?.message ?? e).replace(/^DOCQA_[A-Z_]+:\s*/, "");
}
export const errorCode = (e: unknown): string => /DOCQA_[A-Z_]+/.exec(String((e as Error)?.message ?? e))?.[0] ?? "";
