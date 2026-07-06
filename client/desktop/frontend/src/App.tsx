import { DesktopApp, type AccessChecklistViewModel, type ShellViewModel } from "./wails-bindings";

export interface UtilityViewState {
  shell?: ShellViewModel;
  access?: AccessChecklistViewModel;
  diagnostics?: string;
  error?: string;
}

export async function loadStartupState(): Promise<UtilityViewState> {
  throw new Error("wails shell scaffold not implemented");
}

export function App() {
  void DesktopApp;

  return (
    <main className="utility-shell" aria-label="Local Sync Utility">
      <header>
        <h1>Local Sync Utility</h1>
      </header>
      <section aria-label="Connection">
        <label htmlFor="cloud-api-url">Cloud API URL</label>
        <input id="cloud-api-url" name="cloud-api-url" type="url" />
        <label htmlFor="pairing-code">Pairing code</label>
        <input id="pairing-code" name="pairing-code" type="password" />
        <button type="button">Check Connection</button>
      </section>
      <section aria-label="Access">
        <p>Access status</p>
        <button type="button">Check Access</button>
        <button type="button">Open Full Disk Access Settings</button>
      </section>
      <section aria-label="Sync">
        <button type="button">Manual Sync</button>
        <button type="button">Start Background Sync</button>
        <button type="button">Stop Background Sync</button>
      </section>
      <section aria-label="Diagnostics">
        <button type="button">Copy Diagnostics</button>
      </section>
      <button type="button">Disconnect</button>
    </main>
  );
}
