import { useEffect, useMemo, useState, type ChangeEvent } from "react";
import {
  DesktopApp,
  defaultManualSyncPlaceholder,
  sanitizeDisplayText,
  sanitizeErrorMessage,
  type AccessChecklistViewModel,
  type ManualSyncResult,
  type ShellField,
  type ShellViewModel,
} from "./wails-bindings";

export interface UtilityViewState {
  shell: ShellViewModel;
  access: AccessChecklistViewModel;
  manualSyncPlaceholder: ManualSyncResult;
  diagnostics?: string;
  error?: string;
}

export async function loadStartupState(): Promise<UtilityViewState> {
  const [shell, access, manualSyncPlaceholder] = await Promise.all([
    DesktopApp.Startup().catch((error: unknown) => ({
      ...emptyShell,
      diagnostics: {
        ...emptyShell.diagnostics,
        connectionState: "Recoverable failure",
        lastSanitizedError: sanitizeErrorMessage(error),
      },
    })),
    DesktopApp.CheckAccess().catch((error: unknown) => ({
      ...emptyAccess,
      topLevelStatus: "Access status unavailable",
      diagnostics: sanitizeErrorMessage(error),
      recoverableError: true,
    })),
    DesktopApp.ManualSync().catch(() => defaultManualSyncPlaceholder()),
  ]);

  return {
    shell,
    access,
    manualSyncPlaceholder,
    diagnostics: sanitizeDisplayText(shell.diagnostics.lastSanitizedError || access.diagnostics),
    error: sanitizeDisplayText(shell.diagnostics.lastSanitizedError || access.diagnostics || "") || undefined,
  };
}

export function App() {
  const [view, setView] = useState<UtilityViewState>({
    shell: emptyShell,
    access: emptyAccess,
    manualSyncPlaceholder: defaultManualSyncPlaceholder(),
  });
  const [apiURL, setAPIURL] = useState("");
  const [pairingCode, setPairingCode] = useState("");
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [lastAction, setLastAction] = useState("Ready");

  useEffect(() => {
    let cancelled = false;
    loadStartupState().then((next) => {
      if (!cancelled) {
        setView(next);
        setAPIURL(fieldValue(next.shell.fields, "api_url"));
      }
    });
    return () => {
      cancelled = true;
    };
  }, []);

  const connectionState = useMemo(
    () =>
      fieldValue(view.shell.fields, "connection_state") ||
      view.shell.diagnostics.connectionState ||
      "Not configured",
    [view.shell],
  );
  const backgroundState = useMemo(
    () =>
      fieldValue(view.shell.fields, "background_preference") ||
      view.shell.diagnostics.backgroundPreference ||
      "Paused",
    [view.shell],
  );

  const runShellAction = async (
    name: string,
    action: () => Promise<ShellViewModel>,
    sensitiveValues: string[] = [],
  ) => {
    setBusyAction(name);
    try {
      const shell = await action();
      setView((current: UtilityViewState) => ({
        ...current,
        shell,
        diagnostics: sanitizeDisplayText(shell.diagnostics.lastSanitizedError || current.diagnostics || "", sensitiveValues),
        error: shell.diagnostics.lastSanitizedError
          ? sanitizeDisplayText(shell.diagnostics.lastSanitizedError, sensitiveValues)
          : undefined,
      }));
      setLastAction(name);
    } catch (error) {
      setView((current: UtilityViewState) => ({
        ...current,
        diagnostics: sanitizeErrorMessage(error, sensitiveValues),
        error: sanitizeErrorMessage(error, sensitiveValues),
      }));
    } finally {
      setBusyAction(null);
    }
  };

  const runAccessAction = async (name: string, action: () => Promise<AccessChecklistViewModel>) => {
    setBusyAction(name);
    try {
      const access = await action();
      setView((current: UtilityViewState) => ({
        ...current,
        access,
        diagnostics: sanitizeDisplayText(access.diagnostics || current.diagnostics || ""),
        error: access.recoverableError ? sanitizeDisplayText(access.diagnostics) : undefined,
      }));
      setLastAction(name);
    } catch (error) {
      setView((current: UtilityViewState) => ({
        ...current,
        diagnostics: sanitizeErrorMessage(error),
        error: sanitizeErrorMessage(error),
      }));
    } finally {
      setBusyAction(null);
    }
  };

  const copyDiagnostics = async () => {
    setBusyAction("Copy Diagnostics");
    try {
      const diagnostics = await DesktopApp.CopyDiagnostics();
      setView((current: UtilityViewState) => ({ ...current, diagnostics: sanitizeDisplayText(diagnostics) }));
      setLastAction("Diagnostics copied");
    } catch (error) {
      setView((current: UtilityViewState) => ({
        ...current,
        diagnostics: sanitizeErrorMessage(error),
        error: sanitizeErrorMessage(error),
      }));
    } finally {
      setBusyAction(null);
    }
  };

  const manualSyncPlaceholder = view.manualSyncPlaceholder;

  return (
    <main className="utility-shell compact-utility-grid" aria-label="Local Sync Utility">
      <header className="shell-header">
        <h1>Local Sync Utility</h1>
        <div className="status-strip" aria-label="Status summary">
          <span>{connectionState}</span>
          <span>{view.access.topLevelStatus || "Access not checked"}</span>
          <span>{backgroundState}</span>
        </div>
      </header>

      <section className="panel connection-panel" aria-label="Connection">
        <div className="field-row">
          <label htmlFor="cloud-api-url">Cloud API URL</label>
          <input
            id="cloud-api-url"
            name="cloud-api-url"
            type="url"
            value={apiURL}
            placeholder="https://api.example.com"
            onChange={(event: ChangeEvent<HTMLInputElement>) => setAPIURL(event.currentTarget.value)}
          />
          <button
            type="button"
            onClick={() => void runShellAction("Save API URL", () => DesktopApp.SaveAPIURL(apiURL))}
            disabled={busyAction !== null}
          >
            Save
          </button>
        </div>
        <div className="field-row">
          <label htmlFor="pairing-code">Pairing code</label>
          <input
            id="pairing-code"
            name="pairing-code"
            type="password"
            value={pairingCode}
            autoComplete="one-time-code"
            onChange={(event: ChangeEvent<HTMLInputElement>) => setPairingCode(event.currentTarget.value)}
          />
          <button
            type="button"
            onClick={() =>
              void runShellAction("Pair Device", async () => {
                const shell = await DesktopApp.PairDevice(pairingCode);
                setPairingCode("");
                return shell;
              }, [pairingCode])
            }
            disabled={busyAction !== null || pairingCode.trim() === ""}
          >
            Pair
          </button>
        </div>
        <button
          type="button"
          onClick={() => void runShellAction("Check Connection", DesktopApp.CheckConnection)}
          disabled={busyAction !== null}
        >
          Check Connection
        </button>
      </section>

      <section className="panel access-panel" aria-label="Access">
        <h2>Access</h2>
        <p className="status-text">{view.access.topLevelStatus || "Access status not checked"}</p>
        <div className="button-row">
          <button
            type="button"
            onClick={() => void runAccessAction("Check Access", DesktopApp.CheckAccess)}
            disabled={busyAction !== null}
          >
            Check Access
          </button>
          <button
            type="button"
            onClick={() =>
              void runAccessAction("Open Full Disk Access Settings", DesktopApp.OpenFullDiskAccessSettings)
            }
            disabled={busyAction !== null}
          >
            Open Full Disk Access Settings
          </button>
        </div>
      </section>

      <section className="panel sync-panel" aria-label="Sync">
        <h2>Background Sync</h2>
        <div className="button-row">
          <button
            type="button"
            onClick={() => void DesktopApp.ManualSync()}
            disabled
            aria-disabled="true"
            title={manualSyncPlaceholder.placeholder ? "Manual Sync is a placeholder in this scaffold." : undefined}
          >
            Manual Sync
          </button>
          <button
            type="button"
            onClick={() => void runShellAction("Start Background Sync", DesktopApp.StartBackgroundSync)}
            disabled={busyAction !== null}
          >
            Start Background Sync
          </button>
          <button
            type="button"
            onClick={() => void runShellAction("Stop Background Sync", DesktopApp.StopBackgroundSync)}
            disabled={busyAction !== null}
          >
            Stop Background Sync
          </button>
        </div>
      </section>

      <section className="panel diagnostics-panel" aria-label="Diagnostics">
        <h2>Diagnostics</h2>
        <p>{view.diagnostics || "Startup diagnostics ready."}</p>
        <div className="button-row">
          <button type="button" onClick={() => void copyDiagnostics()} disabled={busyAction !== null}>
            Copy Diagnostics
          </button>
          <button
            type="button"
            onClick={() => void runShellAction("Disconnect", DesktopApp.Disconnect)}
            disabled={busyAction !== null}
          >
            Disconnect
          </button>
        </div>
      </section>

      <footer aria-live="polite">
        <span>{busyAction ? `${busyAction}...` : lastAction}</span>
        {view.error ? <span className="recoverable">Recoverable: {view.error}</span> : null}
      </footer>
    </main>
  );
}

const emptyShell: ShellViewModel = {
  title: "Local Sync Utility",
  fields: [
    { id: "api_url", label: "Cloud API URL", value: "", secret: false, editable: true },
    { id: "pairing_code", label: "Pairing code", value: "", secret: true, editable: true },
    { id: "connection_state", label: "Connection", value: "Not configured", secret: false, editable: false },
    { id: "background_preference", label: "Background Sync", value: "Paused", secret: false, editable: false },
  ],
  actions: [],
  diagnostics: {
    connectionState: "Not configured",
    backgroundPreference: "Paused",
    lastSanitizedError: "",
  },
};

const emptyAccess: AccessChecklistViewModel = {
  topLevelStatus: "Access status not checked",
  sources: [],
  diagnostics: "",
  fallbackInstructions: false,
  recoverableError: false,
  restartGuidance: false,
  checklistShown: true,
  accessibilityLabels: [],
};

function fieldValue(fields: ShellField[], id: string): string {
  return fields.find((field) => field.id === id)?.value ?? "";
}
