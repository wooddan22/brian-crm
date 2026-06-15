import React from "react";
import ReactDOM from "react-dom/client";
import { App } from "./App";
import { loadAuthConfig } from "./auth/config";
import { createCognitoBrowserAuth, createUnavailableBrowserAuth } from "./auth/cognito";
import { AuthProvider, type AuthState } from "./auth/AuthProvider";
import "./index.css";

const authConfig = loadAuthConfig();
const auth = authConfig
  ? createCognitoBrowserAuth(authConfig)
  : createUnavailableBrowserAuth();
const initialState: AuthState | undefined = authConfig
  ? undefined
  : { status: "config_error", message: "Authentication is not configured." };

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <AuthProvider auth={auth} initialState={initialState}>
      <App />
    </AuthProvider>
  </React.StrictMode>,
);
