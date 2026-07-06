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

export interface ManualSyncResult {
  visible: boolean;
  placeholder: boolean;
  scanWork: number;
  extractWork: number;
  uploadWork: number;
  scheduledSyncWork: number;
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

export const DesktopApp = {
  async Startup(): Promise<ShellViewModel> {
    return normalizeShellViewModel(await generatedBoundApp().Startup());
  },
  async SaveAPIURL(rawURL: string): Promise<ShellViewModel> {
    return normalizeShellViewModel(await generatedBoundApp().SaveAPIURL(rawURL));
  },
  async PairDevice(code: string): Promise<ShellViewModel> {
    return normalizeShellViewModel(await generatedBoundApp().PairDevice(code));
  },
  async CheckConnection(): Promise<ShellViewModel> {
    return normalizeShellViewModel(await generatedBoundApp().CheckConnection());
  },
  async StartBackgroundSync(): Promise<ShellViewModel> {
    return normalizeShellViewModel(await generatedBoundApp().StartBackgroundSync());
  },
  async StopBackgroundSync(): Promise<ShellViewModel> {
    return normalizeShellViewModel(await generatedBoundApp().StopBackgroundSync());
  },
  async CheckAccess(): Promise<AccessChecklistViewModel> {
    return normalizeAccessChecklistViewModel(await generatedBoundApp().CheckAccess());
  },
  async OpenFullDiskAccessSettings(): Promise<AccessChecklistViewModel> {
    return normalizeAccessChecklistViewModel(await generatedBoundApp().OpenFullDiskAccessSettings());
  },
  async CopyDiagnostics(): Promise<string> {
    return generatedBoundApp().CopyDiagnostics();
  },
  async Disconnect(): Promise<ShellViewModel> {
    return normalizeShellViewModel(await generatedBoundApp().Disconnect());
  },
  async ManualSync(): Promise<ManualSyncResult> {
    return normalizeManualSyncResult(await generatedBoundApp().ManualSync());
  },
};

export function defaultManualSyncPlaceholder(): ManualSyncResult {
  return {
    visible: true,
    placeholder: true,
    scanWork: 0,
    extractWork: 0,
    uploadWork: 0,
    scheduledSyncWork: 0,
  };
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
    visible: booleanValue(value.visible ?? value.Visible),
    placeholder: booleanValue(value.placeholder ?? value.Placeholder),
    scanWork: numberValue(value.scanWork ?? value.ScanWork),
    extractWork: numberValue(value.extractWork ?? value.ExtractWork),
    uploadWork: numberValue(value.uploadWork ?? value.UploadWork),
    scheduledSyncWork: numberValue(value.scheduledSyncWork ?? value.ScheduledSyncWork),
  };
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
