import { createContext } from "react";
import type { Settings, State, Tenant } from "./api";
import type { Loaded } from "./hooks";

/** App is what every part of the window can use. */
export type App = {
  settings: Settings;
  /** session.connection grows with every sign-in. Go starts all lists over then. */
  session: State;
  tenants: Loaded<Tenant[] | null>;
  /** signIn opens the browser. Pass a problem's signIn to solve that problem. */
  signIn: (problem?: string) => void;
  /** takeCLI changes to whoever is signed in to the Azure CLI, which takes a while. */
  takeCLI: () => void;
  askingCLI: boolean;
  /** enter shows the session that Go has changed to, unless there is a newer one. */
  enter: (s: State) => void;
  /** copy puts a secret, or a part of it, on the clipboard. */
  copy: (vault: string, name: string, version: string, part?: string) => void;
  /** fail shows a problem that belongs to no place in particular. */
  fail: (e: unknown) => void;
  /** save waits for a setting to be saved and shows it. It throws a Problem. */
  save: (call: PromiseLike<void>) => PromiseLike<void>;
};

export const AppContext = createContext<App>(null!);
