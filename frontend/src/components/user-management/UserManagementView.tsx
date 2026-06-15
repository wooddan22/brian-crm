import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import {
  CheckCircle2,
  Pencil,
  RefreshCw,
  Shield,
  ShieldOff,
  Trash2,
  UserPlus,
  XCircle,
} from "lucide-react";
import {
  createUser,
  deleteUser,
  inviteUser,
  listUsers,
  resendInvitation,
  revokeInvitation,
  updateUser,
  type CreateUserRequest,
  type InvitationDTO,
  type InviteUserRequest,
  type UpdateUserRequest,
  type UserDTO,
  type UserRole,
} from "../../api/users";
import { Button } from "../ui/button";
import { Card } from "../ui/card";
import { InviteUserDialog } from "./InviteUserDialog";
import { UserEditor } from "./UserEditor";

export type UserManagementViewProps = {
  initialUsers: UserDTO[];
  invitations?: InvitationDTO[];
};

type EditorState =
  | { mode: "closed"; user?: never }
  | { mode: "create"; user?: never }
  | { mode: "edit"; user: UserDTO };

export function UserManagementView({ initialUsers, invitations = [] }: UserManagementViewProps) {
  const [users, setUsers] = useState<UserDTO[]>(initialUsers);
  const [pendingInvitations, setPendingInvitations] = useState<InvitationDTO[]>(invitations);
  const [editor, setEditor] = useState<EditorState>({ mode: "closed" });
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [busyId, setBusyId] = useState<string>();
  const [error, setError] = useState<string>();

  const refreshUsers = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      setUsers(await listUsers());
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refreshUsers();
  }, [refreshUsers]);

  const activeCount = useMemo(() => users.filter((user) => user.active).length, [users]);

  async function handleEditorSubmit(request: CreateUserRequest) {
    setSaving(true);
    setError(undefined);
    try {
      if (editor.mode === "edit") {
        const updated = await updateUser(editor.user.id ?? "", request);
        setUsers((current) => current.map((user) => (user.id === updated.id ? updated : user)));
      } else {
        const created = await createUser(request);
        setUsers((current) => [created, ...current]);
      }
      setEditor({ mode: "closed" });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function updateTargetUser(user: UserDTO, request: UpdateUserRequest) {
    if (!user.id) {
      setError("Cannot update a user without an ID.");
      return;
    }
    setBusyId(user.id);
    setError(undefined);
    try {
      const updated = await updateUser(user.id, request);
      setUsers((current) => current.map((entry) => (entry.id === updated.id ? updated : entry)));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusyId(undefined);
    }
  }

  async function handleDelete(user: UserDTO) {
    if (!user.id) {
      setError("Cannot delete a user without an ID.");
      return;
    }
    setBusyId(user.id);
    setError(undefined);
    try {
      await deleteUser(user.id);
      setUsers((current) => current.filter((entry) => entry.id !== user.id));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusyId(undefined);
    }
  }

  async function handleInvite(request: InviteUserRequest) {
    setError(undefined);
    try {
      const invitation = await inviteUser(request);
      setPendingInvitations((current) => [invitation, ...current]);
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  async function handleResend(invitation: InvitationDTO) {
    if (!invitation.id) {
      setError("Cannot resend an invitation without an ID.");
      return;
    }
    setBusyId(invitation.id);
    setError(undefined);
    try {
      const resent = await resendInvitation(invitation.id);
      setPendingInvitations((current) =>
        current.map((entry) => (entry.id === resent.id ? resent : entry)),
      );
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusyId(undefined);
    }
  }

  async function handleRevoke(invitation: InvitationDTO) {
    if (!invitation.id) {
      setError("Cannot revoke an invitation without an ID.");
      return;
    }
    setBusyId(invitation.id);
    setError(undefined);
    try {
      await revokeInvitation(invitation.id);
      setPendingInvitations((current) =>
        current.map((entry) =>
          entry.id === invitation.id ? { ...entry, status: "revoked" } : entry,
        ),
      );
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusyId(undefined);
    }
  }

  return (
    <section className="grid gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold">User Management</h2>
          <p className="text-sm text-muted-foreground">
            {users.length} users, {activeCount} active
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="secondary" size="sm" onClick={refreshUsers} disabled={loading}>
            <RefreshCw className="mr-2 h-4 w-4" />
            Refresh
          </Button>
          <Button size="sm" onClick={() => setEditor({ mode: "create" })}>
            <UserPlus className="mr-2 h-4 w-4" />
            Add User
          </Button>
        </div>
      </div>

      {error ? (
        <div className="danger-message">
          {error}
        </div>
      ) : null}

      {editor.mode !== "closed" ? (
        <Card className="p-5">
          <UserEditor
            user={editor.mode === "edit" ? editor.user : undefined}
            busy={saving}
            onCancel={() => setEditor({ mode: "closed" })}
            onSubmit={handleEditorSubmit}
          />
        </Card>
      ) : null}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full min-w-[880px] border-collapse text-left text-sm">
            <thead className="bg-muted text-xs uppercase text-muted-foreground">
              <tr>
                <Column>Email</Column>
                <Column>Name</Column>
                <Column>Company</Column>
                <Column>Phone</Column>
                <Column>Role</Column>
                <Column>Status</Column>
                <Column align="right">Actions</Column>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                <tr>
                  <td className="p-6 text-center text-muted-foreground" colSpan={7}>
                    Loading users...
                  </td>
                </tr>
              ) : users.length === 0 ? (
                <tr>
                  <td className="p-6 text-center text-muted-foreground" colSpan={7}>
                    No users found.
                  </td>
                </tr>
              ) : (
                users.map((user) => (
                  <tr key={user.id ?? user.email} className="border-t border-border">
                    <Cell>
                      <div className="max-w-[16rem] truncate font-medium">{user.email}</div>
                    </Cell>
                    <Cell>{fallback(user.name)}</Cell>
                    <Cell>{fallback(user.company)}</Cell>
                    <Cell>{fallback(user.phone)}</Cell>
                    <Cell>
                      <RoleBadge role={user.role} />
                    </Cell>
                    <Cell>
                      <StatusBadge active={user.active} />
                    </Cell>
                    <Cell align="right">
                      <div className="flex justify-end gap-1">
                        <IconButton
                          label={`Edit ${user.email}`}
                          busy={busyId === user.id}
                          onClick={() => setEditor({ mode: "edit", user })}
                        >
                          <Pencil className="h-4 w-4" />
                        </IconButton>
                        <IconButton
                          label={user.active ? `Disable ${user.email}` : `Enable ${user.email}`}
                          busy={busyId === user.id}
                          onClick={() => updateTargetUser(user, { active: !user.active })}
                        >
                          {user.active ? <XCircle className="h-4 w-4" /> : <CheckCircle2 className="h-4 w-4" />}
                        </IconButton>
                        <IconButton
                          label={
                            user.role === "super_admin"
                              ? `Demote ${user.email}`
                              : `Promote ${user.email}`
                          }
                          busy={busyId === user.id}
                          onClick={() =>
                            updateTargetUser(user, {
                              role: user.role === "super_admin" ? "user" : "super_admin",
                            })
                          }
                        >
                          {user.role === "super_admin" ? (
                            <ShieldOff className="h-4 w-4" />
                          ) : (
                            <Shield className="h-4 w-4" />
                          )}
                        </IconButton>
                        <IconButton
                          label={`Delete ${user.email}`}
                          variant="destructive"
                          busy={busyId === user.id}
                          onClick={() => handleDelete(user)}
                        >
                          <Trash2 className="h-4 w-4" />
                        </IconButton>
                      </div>
                    </Cell>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </Card>

      <InviteUserDialog
        invitations={pendingInvitations}
        busyId={busyId}
        onInvite={handleInvite}
        onResend={handleResend}
        onRevoke={handleRevoke}
      />
    </section>
  );
}

function Column({
  children,
  align = "left",
}: {
  children: ReactNode;
  align?: "left" | "right";
}) {
  return <th className={`px-4 py-3 font-medium ${align === "right" ? "text-right" : ""}`}>{children}</th>;
}

function Cell({
  children,
  align = "left",
}: {
  children: ReactNode;
  align?: "left" | "right";
}) {
  return (
    <td className={`h-14 px-4 py-2 align-middle ${align === "right" ? "text-right" : ""}`}>
      {children}
    </td>
  );
}

function IconButton({
  label,
  busy,
  variant = "secondary",
  children,
  onClick,
}: {
  label: string;
  busy: boolean;
  variant?: "secondary" | "destructive";
  children: ReactNode;
  onClick: () => void;
}) {
  return (
    <Button
      type="button"
      size="icon"
      variant={variant}
      title={label}
      aria-label={label}
      onClick={onClick}
      disabled={busy}
    >
      {children}
    </Button>
  );
}

function RoleBadge({ role }: { role: UserRole }) {
  return (
    <span className="inline-flex min-w-24 justify-center rounded-sm bg-muted px-2 py-1 text-xs font-medium text-muted-foreground">
      {role === "super_admin" ? "Super admin" : "User"}
    </span>
  );
}

function StatusBadge({ active }: { active: boolean }) {
  return (
    <span
      className={
        active
          ? "inline-flex min-w-16 justify-center rounded-sm bg-primary/10 px-2 py-1 text-xs font-medium text-primary"
          : "danger-badge inline-flex min-w-16 justify-center rounded-sm px-2 py-1 text-xs font-medium"
      }
    >
      {active ? "Active" : "Disabled"}
    </span>
  );
}

function fallback(value: string) {
  return value.trim() === "" ? <span className="text-muted-foreground">None</span> : value;
}

function errorMessage(err: unknown) {
  return err instanceof Error ? err.message : "Request failed";
}
