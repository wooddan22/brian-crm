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
}

export interface AccessChecklistViewModel {
  topLevelStatus: string;
  diagnostics: string;
  fallbackInstructions: boolean;
  recoverableError: boolean;
  restartGuidance: boolean;
  checklistShown: boolean;
}

export interface ManualSyncResult {
  visible: boolean;
  placeholder: boolean;
  scanWork: number;
  extractWork: number;
  uploadWork: number;
  scheduledSyncWork: number;
}

const notImplemented = (): never => {
  throw new Error("wails shell scaffold not implemented");
};

export const DesktopApp = {
  Startup: async (): Promise<ShellViewModel> => notImplemented(),
  SaveAPIURL: async (_rawURL: string): Promise<ShellViewModel> => notImplemented(),
  PairDevice: async (_code: string): Promise<ShellViewModel> => notImplemented(),
  CheckConnection: async (): Promise<ShellViewModel> => notImplemented(),
  StartBackgroundSync: async (): Promise<ShellViewModel> => notImplemented(),
  StopBackgroundSync: async (): Promise<ShellViewModel> => notImplemented(),
  CheckAccess: async (): Promise<AccessChecklistViewModel> => notImplemented(),
  OpenFullDiskAccessSettings: async (): Promise<AccessChecklistViewModel> => notImplemented(),
  CopyDiagnostics: async (): Promise<string> => notImplemented(),
  Disconnect: async (): Promise<ShellViewModel> => notImplemented(),
  ManualSync: async (): Promise<ManualSyncResult> => notImplemented(),
};
