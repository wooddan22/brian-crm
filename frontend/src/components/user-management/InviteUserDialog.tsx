import { useState, type FormEvent } from "react";
import { MailPlus, RotateCw, XCircle } from "lucide-react";
import type { InvitationDTO, InviteUserRequest, UserRole } from "../../api/users";
import { Button } from "../ui/button";

export type InviteUserDialogProps = {
  invitations: InvitationDTO[];
  busyId?: string;
  onInvite: (request: InviteUserRequest) => Promise<void>;
  onResend: (invitation: InvitationDTO) => Promise<void>;
  onRevoke: (invitation: InvitationDTO) => Promise<void>;
};

export function InviteUserDialog({
  invitations,
  busyId,
  onInvite,
  onResend,
  onRevoke,
}: InviteUserDialogProps) {
  const [form, setForm] = useState<InviteUserRequest>({ email: "", role: "user" });

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await onInvite(form);
    setForm({ email: "", role: "user" });
  }

  const pendingInvitations = invitations.filter((invitation) => invitation.status === "pending");

  return (
    <section className="grid gap-4 rounded-md border border-border p-4">
      <form className="grid gap-3 sm:grid-cols-[1fr_11rem_auto]" onSubmit={handleSubmit}>
        <label className="grid gap-1 text-sm">
          <span className="text-xs font-medium uppercase text-muted-foreground">Invite email</span>
          <input
            className="field-input"
            type="email"
            value={form.email}
            onChange={(event) => setForm({ ...form, email: event.target.value })}
            required
          />
        </label>
        <label className="grid gap-1 text-sm">
          <span className="text-xs font-medium uppercase text-muted-foreground">Role</span>
          <select
            className="field-input"
            value={form.role}
            onChange={(event) => setForm({ ...form, role: event.target.value as UserRole })}
          >
            <option value="user">User</option>
            <option value="super_admin">Super admin</option>
          </select>
        </label>
        <Button className="self-end" type="submit">
          <MailPlus className="mr-2 h-4 w-4" />
          Invite
        </Button>
      </form>

      <div className="grid gap-2">
        <div className="text-xs font-medium uppercase text-muted-foreground">Pending Invitations</div>
        {pendingInvitations.length === 0 ? (
          <div className="rounded-md border border-dashed border-border p-4 text-sm text-muted-foreground">
            No pending invitations.
          </div>
        ) : (
          pendingInvitations.map((invitation) => {
            const disabled = !invitation.id || busyId === invitation.id;
            return (
              <div
                key={invitation.id ?? invitation.email}
                className="grid gap-3 rounded-md border border-border p-3 text-sm md:grid-cols-[1fr_8rem_auto]"
              >
                <div className="min-w-0">
                  <div className="truncate font-medium">{invitation.email}</div>
                  <div className="text-xs text-muted-foreground">
                    Expires {formatDate(invitation.expires_at)}
                  </div>
                </div>
                <div className="self-center text-xs font-medium uppercase text-muted-foreground">
                  {roleLabel(invitation.role)}
                </div>
                <div className="flex items-center gap-2">
                  <Button
                    type="button"
                    variant="secondary"
                    size="icon"
                    title="Resend invitation"
                    aria-label={`Resend invitation to ${invitation.email}`}
                    onClick={() => onResend(invitation)}
                    disabled={disabled}
                  >
                    <RotateCw className="h-4 w-4" />
                  </Button>
                  <Button
                    type="button"
                    variant="destructive"
                    size="icon"
                    title="Revoke invitation"
                    aria-label={`Revoke invitation to ${invitation.email}`}
                    onClick={() => onRevoke(invitation)}
                    disabled={disabled}
                  >
                    <XCircle className="h-4 w-4" />
                  </Button>
                </div>
              </div>
            );
          })
        )}
      </div>
    </section>
  );
}

function formatDate(value?: string) {
  if (!value) {
    return "unknown";
  }
  return new Intl.DateTimeFormat(undefined, { dateStyle: "medium" }).format(new Date(value));
}

function roleLabel(role: UserRole) {
  return role === "super_admin" ? "Super admin" : "User";
}
