import { requestJSON, ApiError } from "./http";

export type UserRole = "super_admin" | "user";

export type InvitationStatus = "pending" | "accepted" | "revoked";

export type UserDTO = {
  id?: string;
  email: string;
  name: string;
  company: string;
  phone: string;
  notes: string;
  role: UserRole;
  active: boolean;
  created_at?: string;
  updated_at?: string;
};

export type InvitationDTO = {
  id?: string;
  email: string;
  role: UserRole;
  status: InvitationStatus;
  expires_at?: string;
  created_at?: string;
  updated_at?: string;
  accepted_at?: string;
  revoked_at?: string;
  invited_by_user_id?: string;
};

export type CreateUserRequest = {
  email: string;
  name: string;
  company: string;
  phone: string;
  notes: string;
  role: UserRole;
  active: boolean;
};

export type UpdateUserRequest = {
  email?: string;
  name?: string;
  company?: string;
  phone?: string;
  notes?: string;
  role?: UserRole;
  active?: boolean;
};

export type UpdateOwnProfileRequest = {
  name: string;
  company: string;
  phone: string;
  notes: string;
};

export type InviteUserRequest = {
  email: string;
  role: UserRole;
};

export type AcceptInviteRequest = {
  token: string;
  name: string;
  company: string;
  phone: string;
  notes: string;
};

type UsersEnvelope = {
  users: UserDTO[];
};

type UserEnvelope = {
  user: UserDTO;
};

type InvitationEnvelope = {
  invitation: InvitationDTO;
};

export { ApiError };

export async function listUsers(): Promise<UserDTO[]> {
  const data = await requestJSON<UsersEnvelope>("/api/users");
  return data.users;
}

export async function createUser(request: CreateUserRequest): Promise<UserDTO> {
  const data = await requestJSON<UserEnvelope>("/api/users", {
    method: "POST",
    body: request,
  });
  return data.user;
}

export async function updateUser(id: string, request: UpdateUserRequest): Promise<UserDTO> {
  const data = await requestJSON<UserEnvelope>(`/api/users/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: request,
  });
  return data.user;
}

export async function deleteUser(id: string): Promise<void> {
  await requestJSON<void>(`/api/users/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

export async function inviteUser(request: InviteUserRequest): Promise<InvitationDTO> {
  const data = await requestJSON<InvitationEnvelope>("/api/users/invitations", {
    method: "POST",
    body: request,
  });
  return data.invitation;
}

export async function resendInvitation(id: string): Promise<InvitationDTO> {
  const data = await requestJSON<InvitationEnvelope>(
    `/api/users/invitations/${encodeURIComponent(id)}:resend`,
    { method: "POST" },
  );
  return data.invitation;
}

export async function revokeInvitation(id: string): Promise<void> {
  await requestJSON<void>(`/api/users/invitations/${encodeURIComponent(id)}:revoke`, {
    method: "POST",
  });
}

export async function acceptInvite(request: AcceptInviteRequest): Promise<UserDTO> {
  const data = await requestJSON<UserEnvelope>("/api/users/invitations:accept", {
    method: "POST",
    body: request,
  });
  return data.user;
}

export async function getCurrentUser(): Promise<UserDTO> {
  const data = await requestJSON<UserEnvelope>("/api/me");
  return data.user;
}

export async function updateOwnProfile(request: UpdateOwnProfileRequest): Promise<UserDTO> {
  const data = await requestJSON<UserEnvelope>("/api/me", {
    method: "PATCH",
    body: request,
  });
  return data.user;
}
