import { createContext, useContext } from "react";
import type { Me } from "./api";

// The signed-in account, for components that adapt to its role.
export const MeContext = createContext<Me | null>(null);

export function useMe(): Me {
  const me = useContext(MeContext);
  if (!me) throw new Error("useMe outside a signed-in page");
  return me;
}

export function useIsAdmin(): boolean {
  const role = useMe().user.role;
  return role === "owner" || role === "admin";
}

/** useCanEdit: false for viewers, who may only look at their sites. */
export function useCanEdit(): boolean {
  return useMe().user.role !== "viewer";
}
