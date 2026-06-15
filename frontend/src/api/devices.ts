import { requestJSON } from "./http";

export type SyncDeviceDTO = {
  id: string;
  user_id?: string;
  user_email?: string;
  name?: string;
  device_name?: string;
  hostname?: string;
  platform?: string;
  os_version?: string;
  app_version?: string;
  created_at?: string;
  last_used_at?: string;
  updated_at?: string;
  revoked_at?: string;
};

export type CreatePairingCodeRequest = {
  device_name?: string;
};

export type DevicePairingCodeDTO = {
  id?: string;
  code: string;
  expires_at?: string;
  created_at?: string;
};

type DevicesEnvelope = {
  devices: SyncDeviceDTO[];
};

type PairingCodeEnvelope = {
  pairing_code: DevicePairingCodeDTO;
};

export async function listOwnDevices(): Promise<SyncDeviceDTO[]> {
  const data = await requestJSON<DevicesEnvelope>("/api/sync-devices");
  return data.devices ?? [];
}

export async function createPairingCode(input?: CreatePairingCodeRequest): Promise<DevicePairingCodeDTO> {
  const data = await requestJSON<PairingCodeEnvelope>("/api/sync-devices/pairing-codes", {
    method: "POST",
    body: input ?? {},
  });
  return data.pairing_code;
}

export async function revokeOwnDevice(id: string): Promise<void> {
  await requestJSON<void>(`/api/sync-devices/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

export async function listAllDevices(): Promise<SyncDeviceDTO[]> {
  const data = await requestJSON<DevicesEnvelope>("/api/admin/sync-devices");
  return data.devices ?? [];
}

export async function revokeAnyDevice(id: string): Promise<void> {
  await requestJSON<void>(`/api/admin/sync-devices/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}
