import { createContext, useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { ApiError, setDefaultIdTokenProvider } from "../api/http";
import { getCurrentUser, type UserDTO } from "../api/users";
import type { BrowserAuth } from "./cognito";

export type AuthState =
  | { status: "loading" }
  | { status: "signed_out" }
  | { status: "authenticated"; user: UserDTO }
  | { status: "unprovisioned"; message: string }
  | { status: "config_error"; message: string };

export type AuthContextValue = {
  state: AuthState;
  signIn: () => Promise<void>;
  signOut: () => Promise<void>;
  refresh: () => Promise<void>;
  auth: BrowserAuth;
};

export const AuthContext = createContext<AuthContextValue | null>(null);

export type AuthProviderProps = {
  auth: BrowserAuth;
  initialState?: AuthState;
  children: ReactNode;
};

export function AuthProvider({ auth, initialState, children }: AuthProviderProps) {
  const [state, setState] = useState<AuthState>(initialState ?? { status: "loading" });

  const refresh = useCallback(async () => {
    setDefaultIdTokenProvider(auth.getIdToken);
    setState({ status: "loading" });
    try {
      const token = await auth.getIdToken();
      if (!token) {
        setState({ status: "signed_out" });
        return;
      }
      const user = await getCurrentUser();
      if (!user.active) {
        setState({ status: "unprovisioned", message: "Account is disabled." });
        return;
      }
      setState({ status: "authenticated", user });
    } catch (err) {
      if (err instanceof ApiError && err.code === "account_not_provisioned") {
        setState({ status: "unprovisioned", message: err.message });
        return;
      }
      if (err instanceof ApiError && err.status === 401) {
        setState({ status: "signed_out" });
        return;
      }
      setState({
        status: "config_error",
        message: err instanceof Error ? err.message : "Authentication failed.",
      });
    }
  }, [auth]);

  useEffect(() => {
    setDefaultIdTokenProvider(auth.getIdToken);
    if (!initialState) {
      void refresh();
    }
    return () => setDefaultIdTokenProvider(undefined);
  }, [auth, initialState, refresh]);

  const value = useMemo<AuthContextValue>(
    () => ({
      state,
      auth,
      async signIn() {
        await auth.signIn();
      },
      async signOut() {
        await auth.signOut();
        setState({ status: "signed_out" });
      },
      refresh,
    }),
    [auth, refresh, state],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
