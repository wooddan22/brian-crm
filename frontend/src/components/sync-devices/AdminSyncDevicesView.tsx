import { useCallback, useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import {
  listAllDevices,
  revokeAnyDevice,
  type SyncDeviceDTO,
} from "../../api/devices";
import { Button } from "../ui/button";
import { DeviceTable } from "./SyncDevicesView";

export function AdminSyncDevicesView() {
  const [devices, setDevices] = useState<SyncDeviceDTO[]>([]);
  const [loading, setLoading] = useState(false);
  const [busyId, setBusyId] = useState<string>();
  const [error, setError] = useState<string>();

  const refreshDevices = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      setDevices(await listAllDevices());
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refreshDevices();
  }, [refreshDevices]);

  async function handleRevoke(device: SyncDeviceDTO) {
    setBusyId(device.id);
    setError(undefined);
    try {
      await revokeAnyDevice(device.id);
      setDevices((current) =>
        current.map((entry) =>
          entry.id === device.id ? { ...entry, revoked_at: entry.revoked_at ?? new Date().toISOString() } : entry,
        ),
      );
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusyId(undefined);
    }
  }

  return (
    <section aria-label="All sync devices" className="grid gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold">All Sync Devices</h2>
          <p className="text-sm text-muted-foreground">{devices.length} total</p>
        </div>
        <Button variant="secondary" size="sm" onClick={refreshDevices} disabled={loading}>
          <RefreshCw className="mr-2 h-4 w-4" />
          Refresh All Devices
        </Button>
      </div>

      {error ? <div className="danger-message">{error}</div> : null}

      <DeviceTable
        devices={devices}
        loading={loading}
        busyId={busyId}
        emptyText="No sync devices found."
        onRevoke={handleRevoke}
      />
    </section>
  );
}

function errorMessage(err: unknown) {
  return err instanceof Error ? err.message : "Request failed";
}
