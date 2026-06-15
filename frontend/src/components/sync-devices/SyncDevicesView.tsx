import { useCallback, useEffect, useState, type ReactNode } from "react";
import { KeyRound, RefreshCw, Trash2 } from "lucide-react";
import {
  createPairingCode,
  listOwnDevices,
  revokeOwnDevice,
  type DevicePairingCodeDTO,
  type SyncDeviceDTO,
} from "../../api/devices";
import type { UserDTO } from "../../api/users";
import { Button } from "../ui/button";
import { Card } from "../ui/card";

type SyncDevicesViewProps = {
  currentUser?: UserDTO;
};

export function SyncDevicesView({ currentUser }: SyncDevicesViewProps) {
  const [devices, setDevices] = useState<SyncDeviceDTO[]>([]);
  const [pairingCode, setPairingCode] = useState<DevicePairingCodeDTO>();
  const [loading, setLoading] = useState(false);
  const [busyId, setBusyId] = useState<string>();
  const [creatingCode, setCreatingCode] = useState(false);
  const [error, setError] = useState<string>();

  const refreshDevices = useCallback(async () => {
    if (!currentUser?.active) {
      setDevices([]);
      return;
    }
    setLoading(true);
    setError(undefined);
    try {
      setDevices(await listOwnDevices());
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [currentUser?.active]);

  useEffect(() => {
    void refreshDevices();
  }, [refreshDevices]);

  async function handleCreatePairingCode() {
    setCreatingCode(true);
    setPairingCode(undefined);
    setError(undefined);
    try {
      setPairingCode(await createPairingCode());
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setCreatingCode(false);
    }
  }

  async function handleRevoke(device: SyncDeviceDTO) {
    setBusyId(device.id);
    setError(undefined);
    try {
      await revokeOwnDevice(device.id);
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

  if (!currentUser?.active) {
    return null;
  }

  return (
    <section aria-label="Sync devices" className="grid gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold">Sync Devices</h2>
          <p className="text-sm text-muted-foreground">{devices.length} paired</p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="secondary" size="sm" onClick={refreshDevices} disabled={loading}>
            <RefreshCw className="mr-2 h-4 w-4" />
            Refresh
          </Button>
          <Button size="sm" onClick={handleCreatePairingCode} disabled={creatingCode}>
            <KeyRound className="mr-2 h-4 w-4" />
            {creatingCode ? "Creating" : "Create Pairing Code"}
          </Button>
        </div>
      </div>

      {error ? <div className="danger-message">{error}</div> : null}

      {pairingCode ? (
        <Card className="p-4">
          <div className="grid gap-1">
            <span className="text-xs font-medium uppercase text-muted-foreground">Pairing Code</span>
            <code className="w-fit rounded-md bg-muted px-3 py-2 text-lg font-semibold tracking-normal">
              {pairingCode.code}
            </code>
            {pairingCode.expires_at ? (
              <span className="text-xs text-muted-foreground">Expires {formatDate(pairingCode.expires_at)}</span>
            ) : null}
          </div>
        </Card>
      ) : null}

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

type DeviceTableProps = {
  devices: SyncDeviceDTO[];
  loading: boolean;
  busyId?: string;
  emptyText: string;
  onRevoke: (device: SyncDeviceDTO) => void | Promise<void>;
};

export function DeviceTable({ devices, loading, busyId, emptyText, onRevoke }: DeviceTableProps) {
  return (
    <Card className="overflow-hidden">
      <div className="overflow-x-auto">
        <table className="w-full min-w-[760px] border-collapse text-left text-sm">
          <thead className="bg-muted text-xs uppercase text-muted-foreground">
            <tr>
              <Column>Device</Column>
              <Column>Hostname</Column>
              <Column>OS</Column>
              <Column>App</Column>
              <Column>Last Used</Column>
              <Column>Status</Column>
              <Column align="right">Actions</Column>
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr>
                <td className="p-6 text-center text-muted-foreground" colSpan={7}>
                  Loading devices...
                </td>
              </tr>
            ) : devices.length === 0 ? (
              <tr>
                <td className="p-6 text-center text-muted-foreground" colSpan={7}>
                  {emptyText}
                </td>
              </tr>
            ) : (
              devices.map((device) => {
                const name = deviceName(device);
                const revoked = Boolean(device.revoked_at);
                return (
                  <tr key={device.id} className="border-t border-border">
                    <Cell>
                      <div className="max-w-[16rem] truncate font-medium">{name}</div>
                      {device.user_email ? (
                        <div className="max-w-[16rem] truncate text-xs text-muted-foreground">
                          {device.user_email}
                        </div>
                      ) : null}
                    </Cell>
                    <Cell>{fallback(device.hostname)}</Cell>
                    <Cell>{fallback(device.os_version ?? device.platform)}</Cell>
                    <Cell>{fallback(device.app_version)}</Cell>
                    <Cell>{device.last_used_at ? formatDate(device.last_used_at) : "Never"}</Cell>
                    <Cell>
                      <span className={revoked ? "status-badge status-badge-inactive" : "status-badge status-badge-active"}>
                        {revoked ? "revoked" : "active"}
                      </span>
                    </Cell>
                    <Cell align="right">
                      <Button
                        variant="destructive"
                        size="sm"
                        disabled={revoked || busyId === device.id}
                        onClick={() => void onRevoke(device)}
                      >
                        <Trash2 className="mr-2 h-4 w-4" />
                        Revoke {name}
                      </Button>
                    </Cell>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </Card>
  );
}

function Column({
  children,
  align = "left",
}: {
  children: ReactNode;
  align?: "left" | "right";
}) {
  return <th className={align === "right" ? "px-4 py-3 text-right" : "px-4 py-3"}>{children}</th>;
}

function Cell({
  children,
  align = "left",
}: {
  children: ReactNode;
  align?: "left" | "right";
}) {
  return <td className={align === "right" ? "px-4 py-3 text-right" : "px-4 py-3"}>{children}</td>;
}

function deviceName(device: SyncDeviceDTO) {
  return device.device_name || device.name || device.hostname || "Unnamed device";
}

function fallback(value?: string) {
  return value && value.trim() !== "" ? value : "-";
}

function formatDate(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return date.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
}

function errorMessage(err: unknown) {
  return err instanceof Error ? err.message : "Request failed";
}
