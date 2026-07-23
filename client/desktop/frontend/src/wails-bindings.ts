export interface ShellField {
  id: string;
  label: string;
  value: string;
  secret: boolean;
  editable: boolean;
}

export interface ShellAction {
  id: string;
  label: string;
}

export interface ShellDiagnostics {
  apiURL?: string;
  deviceName?: string;
  appVersion?: string;
  connectionState?: string;
  lastCheckResult?: string;
  lastSanitizedError?: string;
  backgroundPreference?: string;
}

export interface ShellViewModel {
  title: string;
  fields: ShellField[];
  actions: ShellAction[];
  diagnostics: ShellDiagnostics;
  forbiddenViews?: string[];
}

export interface AccessSourceRow {
  source: string;
  state: string;
  copy: string[];
  actions: string[];
  accessibilityLabel: string;
}

export interface AccessChecklistViewModel {
  topLevelStatus: string;
  sources: AccessSourceRow[];
  diagnostics: string;
  fallbackInstructions: boolean;
  recoverableError: boolean;
  restartGuidance: boolean;
  checklistShown: boolean;
  accessibilityLabels: string[];
}

export interface ManualSyncProgressEvent {
  status: string;
  streamContext: string;
  attemptedCount: number;
  createdCount: number;
  duplicateCount: number;
  invalidCount: number;
  quarantinedCount: number;
  errorCount: number;
  latestError: string;
}

export interface ManualSyncStreamSummary {
  id: string;
  attemptedCount: number;
}

export interface ManualSyncRunSummary {
  id: string;
  outcome: string;
  sourceSummaries: ManualSyncStreamSummary[];
  attemptedCount: number;
  createdCount: number;
  duplicateCount: number;
  invalidCount: number;
  quarantinedCount: number;
  errorCount: number;
  watermark: string;
  retryEligibleCount: number;
  sanitizedErrors: string[];
}

export interface ManualSyncResult {
  status: string;
  outcome: string;
  visibleStatus: string;
  progress: ManualSyncProgressEvent;
  history: ManualSyncRunSummary;
  requiresAction: boolean;
  blockers: string[];
  recoveryActions: string[];
  sanitizedDiagnostics: string[];
  currentWatermark: string;
  runStarted: boolean;
  rejected: boolean;
  sourceAccessRecoverable: boolean;
  deviceUnauthorized: boolean;
  retryEligibleWork: string[];
}

type GeneratedBoundApp = {
  Startup: () => Promise<unknown>;
  SaveAPIURL: (rawURL: string) => Promise<unknown>;
  PairDevice: (code: string) => Promise<unknown>;
  CheckConnection: () => Promise<unknown>;
  StartBackgroundSync: () => Promise<unknown>;
  StopBackgroundSync: () => Promise<unknown>;
  CheckAccess: () => Promise<unknown>;
  OpenFullDiskAccessSettings: () => Promise<unknown>;
  CopyDiagnostics: () => Promise<string>;
  Disconnect: () => Promise<unknown>;
  ManualSync: () => Promise<unknown>;
};

declare global {
  interface Window {
    go?: {
      wailsshell?: {
        BoundApp?: GeneratedBoundApp;
      };
      main?: {
        BoundApp?: GeneratedBoundApp;
      };
    };
  }
}

const redacted = "[REDACTED]";
const pairingCodePattern = /\bPAIR-[A-Za-z0-9-]+\b/g;
const bearerTokenPattern = /\bBearer\s+[A-Za-z0-9._~+/=-]+/gi;
const tokenLikePattern =
  /\b(?:[A-Za-z0-9._~+/=]+-[A-Za-z0-9._~+/=-]*token[A-Za-z0-9._~+/=-]*|[A-Za-z0-9._~+/=-]*token[A-Za-z0-9._~+/=]*-[A-Za-z0-9._~+/=-]+)\b/gi;

export const DesktopApp = {
  async Startup(): Promise<ShellViewModel> {
    return sanitizeShellViewModel(normalizeShellViewModel(await generatedBoundApp().Startup()));
  },
  async SaveAPIURL(rawURL: string): Promise<ShellViewModel> {
    return sanitizeShellViewModel(normalizeShellViewModel(await generatedBoundApp().SaveAPIURL(rawURL)));
  },
  async PairDevice(code: string): Promise<ShellViewModel> {
    return sanitizeShellViewModel(normalizeShellViewModel(await generatedBoundApp().PairDevice(code)), [code]);
  },
  async CheckConnection(): Promise<ShellViewModel> {
    return sanitizeShellViewModel(normalizeShellViewModel(await generatedBoundApp().CheckConnection()));
  },
  async StartBackgroundSync(): Promise<ShellViewModel> {
    return sanitizeShellViewModel(normalizeShellViewModel(await generatedBoundApp().StartBackgroundSync()));
  },
  async StopBackgroundSync(): Promise<ShellViewModel> {
    return sanitizeShellViewModel(normalizeShellViewModel(await generatedBoundApp().StopBackgroundSync()));
  },
  async CheckAccess(): Promise<AccessChecklistViewModel> {
    return sanitizeAccessChecklistViewModel(normalizeAccessChecklistViewModel(await generatedBoundApp().CheckAccess()));
  },
  async OpenFullDiskAccessSettings(): Promise<AccessChecklistViewModel> {
    return sanitizeAccessChecklistViewModel(
      normalizeAccessChecklistViewModel(await generatedBoundApp().OpenFullDiskAccessSettings()),
    );
  },
  async CopyDiagnostics(): Promise<string> {
    return sanitizeDisplayText(await generatedBoundApp().CopyDiagnostics());
  },
  async Disconnect(): Promise<ShellViewModel> {
    return sanitizeShellViewModel(normalizeShellViewModel(await generatedBoundApp().Disconnect()));
  },
  async ManualSync(): Promise<ManualSyncResult> {
    return sanitizeManualSyncResult(normalizeManualSyncResult(await generatedBoundApp().ManualSync()));
  },
};

export function sanitizeDisplayText(text: string, sensitiveValues: string[] = []): string {
  let sanitized = text;
  for (const value of sensitiveValues) {
    if (value) {
      sanitized = sanitized.replace(new RegExp(escapeRegExp(value), "g"), redacted);
    }
  }
  return sanitized
    .replace(bearerTokenPattern, redacted)
    .replace(pairingCodePattern, redacted)
    .replace(tokenLikePattern, redacted)
    .replace(/(?:\/Users\/[^\s]+|[A-Za-z]:\\[^\s]+)/g, redacted)
    .replace(/\b(?:Subject|From|Body|Message-ID):[^\n\r]*/gi, redacted);
}

export function sanitizeErrorMessage(error: unknown, sensitiveValues: string[] = []): string {
  if (error instanceof Error) {
    return sanitizeDisplayText(error.message, sensitiveValues);
  }
  return sanitizeDisplayText(String(error || "Recoverable desktop state unavailable"), sensitiveValues);
}

function generatedBoundApp(): GeneratedBoundApp {
  const boundApp = window.go?.wailsshell?.BoundApp ?? window.go?.main?.BoundApp;
  if (!boundApp) {
    throw new Error("Wails bindings unavailable");
  }
  return boundApp;
}

function normalizeShellViewModel(raw: unknown): ShellViewModel {
  const value = objectValue(raw);
  return {
    title: stringValue(value.title ?? value.Title, "Local Sync Utility"),
    fields: arrayValue(value.fields ?? value.Fields).map(normalizeShellField),
    actions: arrayValue(value.actions ?? value.Actions).map(normalizeShellAction),
    diagnostics: normalizeShellDiagnostics(value.diagnostics ?? value.Diagnostics),
    forbiddenViews: arrayValue(value.forbiddenViews ?? value.ForbiddenViews).map((item) => stringValue(item)),
  };
}

function normalizeShellField(raw: unknown): ShellField {
  const value = objectValue(raw);
  return {
    id: stringValue(value.id ?? value.ID),
    label: stringValue(value.label ?? value.Label),
    value: stringValue(value.value ?? value.Value),
    secret: booleanValue(value.secret ?? value.Secret),
    editable: booleanValue(value.editable ?? value.Editable),
  };
}

function normalizeShellAction(raw: unknown): ShellAction {
  const value = objectValue(raw);
  return {
    id: stringValue(value.id ?? value.ID),
    label: stringValue(value.label ?? value.Label),
  };
}

function normalizeShellDiagnostics(raw: unknown): ShellDiagnostics {
  const value = objectValue(raw);
  return {
    apiURL: optionalString(value.apiURL ?? value.APIURL),
    deviceName: optionalString(value.deviceName ?? value.DeviceName),
    appVersion: optionalString(value.appVersion ?? value.AppVersion),
    connectionState: optionalString(value.connectionState ?? value.ConnectionState),
    lastCheckResult: optionalString(value.lastCheckResult ?? value.LastCheckResult),
    lastSanitizedError: optionalString(value.lastSanitizedError ?? value.LastSanitizedError),
    backgroundPreference: optionalString(value.backgroundPreference ?? value.BackgroundPreference),
  };
}

function normalizeAccessChecklistViewModel(raw: unknown): AccessChecklistViewModel {
  const value = objectValue(raw);
  return {
    topLevelStatus: stringValue(value.topLevelStatus ?? value.TopLevelStatus),
    sources: arrayValue(value.sources ?? value.Sources).map(normalizeAccessSourceRow),
    diagnostics: stringValue(value.diagnostics ?? value.Diagnostics),
    fallbackInstructions: booleanValue(value.fallbackInstructions ?? value.FallbackInstructions),
    recoverableError: booleanValue(value.recoverableError ?? value.RecoverableError),
    restartGuidance: booleanValue(value.restartGuidance ?? value.RestartGuidance),
    checklistShown: booleanValue(value.checklistShown ?? value.ChecklistShown),
    accessibilityLabels: arrayValue(value.accessibilityLabels ?? value.AccessibilityLabels).map((item) =>
      stringValue(item),
    ),
  };
}

function normalizeAccessSourceRow(raw: unknown): AccessSourceRow {
  const value = objectValue(raw);
  return {
    source: stringValue(value.source ?? value.Source),
    state: stringValue(value.state ?? value.State),
    copy: arrayValue(value.copy ?? value.Copy).map((item) => stringValue(item)),
    actions: arrayValue(value.actions ?? value.Actions).map((item) => stringValue(item)),
    accessibilityLabel: stringValue(value.accessibilityLabel ?? value.AccessibilityLabel),
  };
}

function normalizeManualSyncResult(raw: unknown): ManualSyncResult {
  const value = objectValue(raw);
  return {
    status: stringValue(value.status ?? value.Status),
    outcome: stringValue(value.outcome ?? value.Outcome),
    visibleStatus: stringValue(value.visibleStatus ?? value.VisibleStatus),
    progress: normalizeManualSyncProgress(value.progress ?? value.Progress),
    history: normalizeManualSyncHistory(value.history ?? value.History),
    requiresAction: booleanValue(value.requiresAction ?? value.RequiresAction),
    blockers: arrayValue(value.blockers ?? value.Blockers).map((item) => stringValue(item)),
    recoveryActions: arrayValue(value.recoveryActions ?? value.RecoveryActions).map((item) => stringValue(item)),
    sanitizedDiagnostics: arrayValue(value.sanitizedDiagnostics ?? value.SanitizedDiagnostics).map((item) =>
      stringValue(item),
    ),
    currentWatermark: stringValue(value.currentWatermark ?? value.CurrentWatermark),
    runStarted: booleanValue(value.runStarted ?? value.RunStarted),
    rejected: booleanValue(value.rejected ?? value.Rejected),
    sourceAccessRecoverable: booleanValue(value.sourceAccessRecoverable ?? value.SourceAccessRecoverable),
    deviceUnauthorized: booleanValue(value.deviceUnauthorized ?? value.DeviceUnauthorized),
    retryEligibleWork: arrayValue(value.retryEligibleWork ?? value.RetryEligibleWork).map((item) =>
      stringValue(item),
    ),
  };
}

function normalizeManualSyncProgress(raw: unknown): ManualSyncProgressEvent {
  const value = objectValue(raw);
  return {
    status: stringValue(value.status ?? value.Status),
    streamContext: stringValue(value.streamContext ?? value.StreamContext),
    attemptedCount: numberValue(value.attemptedCount ?? value.AttemptedCount),
    createdCount: numberValue(value.createdCount ?? value.CreatedCount),
    duplicateCount: numberValue(value.duplicateCount ?? value.DuplicateCount),
    invalidCount: numberValue(value.invalidCount ?? value.InvalidCount),
    quarantinedCount: numberValue(value.quarantinedCount ?? value.QuarantinedCount),
    errorCount: numberValue(value.errorCount ?? value.ErrorCount),
    latestError: stringValue(value.latestError ?? value.LatestError),
  };
}

function normalizeManualSyncHistory(raw: unknown): ManualSyncRunSummary {
  const value = objectValue(raw);
  return {
    id: stringValue(value.id ?? value.ID),
    outcome: stringValue(value.outcome ?? value.Outcome),
    sourceSummaries: arrayValue(value.sourceSummaries ?? value.SourceSummaries).map(normalizeManualSyncStreamSummary),
    attemptedCount: numberValue(value.attemptedCount ?? value.AttemptedCount),
    createdCount: numberValue(value.createdCount ?? value.CreatedCount),
    duplicateCount: numberValue(value.duplicateCount ?? value.DuplicateCount),
    invalidCount: numberValue(value.invalidCount ?? value.InvalidCount),
    quarantinedCount: numberValue(value.quarantinedCount ?? value.QuarantinedCount),
    errorCount: numberValue(value.errorCount ?? value.ErrorCount),
    watermark: stringValue(value.watermark ?? value.Watermark),
    retryEligibleCount: numberValue(value.retryEligibleCount ?? value.RetryEligibleCount),
    sanitizedErrors: arrayValue(value.sanitizedErrors ?? value.SanitizedErrors).map((item) => stringValue(item)),
  };
}

function normalizeManualSyncStreamSummary(raw: unknown): ManualSyncStreamSummary {
  const value = objectValue(raw);
  return {
    id: stringValue(value.id ?? value.ID),
    attemptedCount: numberValue(value.attemptedCount ?? value.AttemptedCount),
  };
}

function sanitizeManualSyncResult(result: ManualSyncResult, sensitiveValues: string[] = []): ManualSyncResult {
  return {
    ...result,
    status: sanitizeDisplayText(result.status, sensitiveValues),
    outcome: sanitizeDisplayText(result.outcome, sensitiveValues),
    visibleStatus: sanitizeDisplayText(result.visibleStatus, sensitiveValues),
    progress: {
      ...result.progress,
      status: sanitizeDisplayText(result.progress.status, sensitiveValues),
      streamContext: sanitizeDisplayText(result.progress.streamContext, sensitiveValues),
      latestError: sanitizeDisplayText(result.progress.latestError, sensitiveValues),
    },
    history: {
      ...result.history,
      id: sanitizeDisplayText(result.history.id, sensitiveValues),
      outcome: sanitizeDisplayText(result.history.outcome, sensitiveValues),
      sourceSummaries: result.history.sourceSummaries.map((summary) => ({
        ...summary,
        id: sanitizeDisplayText(summary.id, sensitiveValues),
      })),
      watermark: sanitizeDisplayText(result.history.watermark, sensitiveValues),
      sanitizedErrors: result.history.sanitizedErrors.map((value) => sanitizeDisplayText(value, sensitiveValues)),
    },
    blockers: result.blockers.map((value) => sanitizeDisplayText(value, sensitiveValues)),
    recoveryActions: result.recoveryActions.map((value) => sanitizeDisplayText(value, sensitiveValues)),
    sanitizedDiagnostics: result.sanitizedDiagnostics.map((value) => sanitizeDisplayText(value, sensitiveValues)),
    currentWatermark: sanitizeDisplayText(result.currentWatermark, sensitiveValues),
    retryEligibleWork: result.retryEligibleWork.map((value) => sanitizeDisplayText(value, sensitiveValues)),
  };
}

function sanitizeShellViewModel(shell: ShellViewModel, sensitiveValues: string[] = []): ShellViewModel {
  return {
    title: sanitizeDisplayText(shell.title, sensitiveValues),
    fields: shell.fields.map((field) => ({
      id: sanitizeDisplayText(field.id, sensitiveValues),
      label: sanitizeDisplayText(field.label, sensitiveValues),
      value: sanitizeDisplayText(field.value, sensitiveValues),
      secret: field.secret,
      editable: field.editable,
    })),
    actions: shell.actions.map((action) => ({
      id: sanitizeDisplayText(action.id, sensitiveValues),
      label: sanitizeDisplayText(action.label, sensitiveValues),
    })),
    diagnostics: {
      apiURL: sanitizeOptionalText(shell.diagnostics.apiURL, sensitiveValues),
      deviceName: sanitizeOptionalText(shell.diagnostics.deviceName, sensitiveValues),
      appVersion: sanitizeOptionalText(shell.diagnostics.appVersion, sensitiveValues),
      connectionState: sanitizeOptionalText(shell.diagnostics.connectionState, sensitiveValues),
      lastCheckResult: sanitizeOptionalText(shell.diagnostics.lastCheckResult, sensitiveValues),
      lastSanitizedError: sanitizeOptionalText(shell.diagnostics.lastSanitizedError, sensitiveValues),
      backgroundPreference: sanitizeOptionalText(shell.diagnostics.backgroundPreference, sensitiveValues),
    },
    forbiddenViews: shell.forbiddenViews?.map((value) => sanitizeDisplayText(value, sensitiveValues)),
  };
}

function sanitizeAccessChecklistViewModel(
  access: AccessChecklistViewModel,
  sensitiveValues: string[] = [],
): AccessChecklistViewModel {
  return {
    topLevelStatus: sanitizeDisplayText(access.topLevelStatus, sensitiveValues),
    sources: access.sources.map((source) => ({
      source: sanitizeDisplayText(source.source, sensitiveValues),
      state: sanitizeDisplayText(source.state, sensitiveValues),
      copy: source.copy.map((value) => sanitizeDisplayText(value, sensitiveValues)),
      actions: source.actions.map((value) => sanitizeDisplayText(value, sensitiveValues)),
      accessibilityLabel: sanitizeDisplayText(source.accessibilityLabel, sensitiveValues),
    })),
    diagnostics: sanitizeDisplayText(access.diagnostics, sensitiveValues),
    fallbackInstructions: access.fallbackInstructions,
    recoverableError: access.recoverableError,
    restartGuidance: access.restartGuidance,
    checklistShown: access.checklistShown,
    accessibilityLabels: access.accessibilityLabels.map((value) => sanitizeDisplayText(value, sensitiveValues)),
  };
}

function sanitizeOptionalText(value: string | undefined, sensitiveValues: string[]): string | undefined {
  return value === undefined ? undefined : sanitizeDisplayText(value, sensitiveValues);
}

function objectValue(raw: unknown): Record<string, unknown> {
  if (raw && typeof raw === "object") {
    return raw as Record<string, unknown>;
  }
  return {};
}

function arrayValue(raw: unknown): unknown[] {
  return Array.isArray(raw) ? raw : [];
}

function stringValue(raw: unknown, fallback = ""): string {
  return typeof raw === "string" ? raw : fallback;
}

function optionalString(raw: unknown): string | undefined {
  return typeof raw === "string" && raw !== "" ? raw : undefined;
}

function booleanValue(raw: unknown): boolean {
  return raw === true;
}

function numberValue(raw: unknown): number {
  return typeof raw === "number" ? raw : 0;
}

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}
