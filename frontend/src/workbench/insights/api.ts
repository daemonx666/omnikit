import { Call } from "@wailsio/runtime";
export const call = <T>(method: string, ...args: unknown[]): Promise<T> =>
  Call.ByName(`github.com/daemonx666/omnikit/internal/insights.Service.${method}`, ...args);
export function load<T>(key: string, fallback: T): T {
  try {
    const value = localStorage.getItem(`insights.${key}`);
    return value ? (JSON.parse(value) as T) : fallback;
  } catch {
    return fallback;
  }
}
export function save(key: string, value: unknown) {
  localStorage.setItem(`insights.${key}`, JSON.stringify(value));
}
export interface Article {
  title: string;
  link: string;
  description: string;
  published: string;
  source: string;
}
