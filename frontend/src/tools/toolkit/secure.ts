import { isInApp } from "../../stores/settings";
import * as SecureStore from "../../../bindings/github.com/daemonx666/omnikit/internal/securestore/service";

/**
 * Encrypted storage for secrets (TOTP keys and similar). In the app the data is
 * encrypted with a key held in the OS keychain. In browser-only dev mode it
 * falls back to sessionStorage, which is cleared when the tab closes.
 */
export async function secureLoad(name: string): Promise<string> {
  if (isInApp()) return SecureStore.Load(name);
  return sessionStorage.getItem(`omnikit.secure.${name}`) ?? "";
}

export async function secureSave(name: string, value: string): Promise<void> {
  if (isInApp()) return SecureStore.Save(name, value);
  sessionStorage.setItem(`omnikit.secure.${name}`, value);
}
