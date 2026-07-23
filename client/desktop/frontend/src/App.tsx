import { useEffect, useMemo, useRef, useState, type ChangeEvent } from "react";
import {
  DesktopApp,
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
  manualSyncResult?: ManualSyncResult;
  diagnostics?: string;
  error?: string;
}

export async function loadStartupState(): Promise<UtilityViewState> {
  const [shell, access] = await Promise.all([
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
  ]);

  return {
    shell,
    access,
    diagnostics: sanitizeDisplayText(shell.diagnostics.lastSanitizedError || access.diagnostics),
    error: sanitizeDisplayText(shell.diagnostics.lastSanitizedError || access.diagnostics || "") || undefined,
  };
}

export function App() {
  const [view, setView] = useState<UtilityViewState>({
    shell: emptyShell,
    access: emptyAccess,
  });
  const [apiURL, setAPIURL] = useState("");
  const [pairingCode, setPairingCode] = useState("");
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [lastAction, setLastAction] = useState("Ready");
  const manualSyncActiveRef = useRef(false);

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

  const runManualSync = async () => {
    if (busyAction !== null || manualSyncActiveRef.current) {
      return;
    }
    manualSyncActiveRef.current = true;
    setBusyAction("Manual Sync");
    try {
      const result = await DesktopApp.ManualSync();
      const latestDiagnostics = manualSyncDiagnostics(result);
      setView((current: UtilityViewState) => ({
        ...current,
        manualSyncResult: result,
        diagnostics: latestDiagnostics || current.diagnostics,
        error: result.rejected || result.requiresAction || result.progress.errorCount > 0 ? latestDiagnostics : undefined,
      }));
      setLastAction(result.visibleStatus || result.progress.status || "Manual Sync complete");
    } catch (error) {
      setView((current: UtilityViewState) => ({
        ...current,
        diagnostics: sanitizeErrorMessage(error),
        error: sanitizeErrorMessage(error),
      }));
    } finally {
      manualSyncActiveRef.current = false;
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

  const manualSyncGateBlockedReason = useMemo(
    () => manualSyncBlockedReason(view.shell, view.access, busyAction),
    [view.shell, view.access, busyAction],
  );
  const manualSyncDisabled = manualSyncGateBlockedReason !== undefined;
  const manualSyncResult = view.manualSyncResult;
  const manualSyncStatusText =
    manualSyncResult?.progress.status ||
    manualSyncResult?.visibleStatus ||
    manualSyncGateBlockedReason ||
    "Manual Sync ready";
  const manualSyncLatestError = manualSyncResult ? manualSyncDiagnostics(manualSyncResult) : "";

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
        <h2>Sync</h2>
        <p className="status-text">{manualSyncStatusText}</p>
        {manualSyncResult ? (
          <div className="manual-sync-progress" aria-live="polite">
            <span>Attempted {manualSyncResult.progress.attemptedCount}</span>
            <span>Created {manualSyncResult.progress.createdCount}</span>
            <span>Duplicates {manualSyncResult.progress.duplicateCount}</span>
            <span>Errors {manualSyncResult.progress.errorCount}</span>
          </div>
        ) : null}
        {manualSyncResult ? (
          <p className="manual-sync-latest">
            Latest result: {manualSyncResult.history.outcome || manualSyncResult.outcome || manualSyncResult.status}
            {manualSyncResult.history.watermark ? ` - ${manualSyncResult.history.watermark}` : ""}
          </p>
        ) : null}
        {manualSyncLatestError ? <p className="recoverable">{manualSyncLatestError}</p> : null}
        <div className="button-row">
          <button
            type="button"
            onClick={() => void runManualSync()}
            disabled={manualSyncDisabled}
            aria-disabled={manualSyncDisabled}
            aria-busy={busyAction === "Manual Sync"}
            title={manualSyncGateBlockedReason}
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

function manualSyncBlockedReason(
  shell: ShellViewModel,
  access: AccessChecklistViewModel,
  busyAction: string | null,
): string | undefined {
  if (busyAction === "Manual Sync") {
    return "Manual Sync is running";
  }
  if (busyAction !== null) {
    return `${busyAction} is running`;
  }
  if (fieldValue(shell.fields, "api_url").trim() === "") {
    return "Save Cloud API URL";
  }
  if (!appleMailAccessReady(access)) {
    return access.topLevelStatus || "Check Apple Mail access";
  }
  return undefined;
}

function appleMailAccessReady(access: AccessChecklistViewModel): boolean {
  const topLevel = access.topLevelStatus.toLowerCase();
  if (
    access.recoverableError ||
    topLevel.includes("not checked") ||
    topLevel.includes("needed") ||
    topLevel.includes("partial") ||
    topLevel.includes("unavailable")
  ) {
    return false;
  }
  const appleMail = access.sources.find((source) => source.source.toLowerCase().includes("apple"));
  return appleMail ? appleMail.state.toLowerCase() === "ready" : topLevel === "ready";
}

function manualSyncDiagnostics(result: ManualSyncResult): string {
  const latest =
    result.progress.latestError ||
    lastText(result.sanitizedDiagnostics) ||
    lastText(result.history.sanitizedErrors) ||
    (result.rejected ? result.visibleStatus : "");
  return sanitizeDisplayText(latest);
}

function lastText(values: string[]): string {
  for (let index = values.length - 1; index >= 0; index -= 1) {
    const value = values[index].trim();
    if (value !== "") {
      return value;
    }
  }
  return "";
}
