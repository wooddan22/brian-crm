import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import type { CreateUserRequest, UserDTO, UserRole } from "../../api/users";
import { Button } from "../ui/button";

export type UserEditorProps = {
  user?: UserDTO;
  busy?: boolean;
  onCancel: () => void;
  onSubmit: (request: CreateUserRequest) => Promise<void>;
};

const emptyForm: CreateUserRequest = {
  email: "",
  name: "",
  company: "",
  phone: "",
  notes: "",
  role: "user",
  active: true,
};

export function UserEditor({ user, busy = false, onCancel, onSubmit }: UserEditorProps) {
  const [form, setForm] = useState<CreateUserRequest>(emptyForm);

  useEffect(() => {
    setForm(
      user
        ? {
            email: user.email,
            name: user.name,
            company: user.company,
            phone: user.phone,
            notes: user.notes,
            role: user.role,
            active: user.active,
          }
        : emptyForm,
    );
  }, [user]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await onSubmit(form);
  }

  return (
    <form className="grid gap-4" onSubmit={handleSubmit}>
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-sm font-semibold">{user ? "Edit User" : "Create User"}</h3>
        <div className="flex items-center gap-2">
          <Button type="button" variant="secondary" size="sm" onClick={onCancel} disabled={busy}>
            Cancel
          </Button>
          <Button type="submit" size="sm" disabled={busy}>
            {busy ? "Saving" : "Save"}
          </Button>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-2">
        <Field label="Email">
          <input
            className="field-input"
            type="email"
            value={form.email}
            onChange={(event) => setForm({ ...form, email: event.target.value })}
            required
            disabled={busy}
          />
        </Field>
        <Field label="Name">
          <input
            className="field-input"
            value={form.name}
            onChange={(event) => setForm({ ...form, name: event.target.value })}
            disabled={busy}
          />
        </Field>
        <Field label="Company">
          <input
            className="field-input"
            value={form.company}
            onChange={(event) => setForm({ ...form, company: event.target.value })}
            disabled={busy}
          />
        </Field>
        <Field label="Phone">
          <input
            className="field-input"
            value={form.phone}
            onChange={(event) => setForm({ ...form, phone: event.target.value })}
            disabled={busy}
          />
        </Field>
        <Field label="Role">
          <select
            className="field-input"
            value={form.role}
            onChange={(event) => setForm({ ...form, role: event.target.value as UserRole })}
            disabled={busy}
          >
            <option value="user">User</option>
            <option value="super_admin">Super admin</option>
          </select>
        </Field>
        <label className="mt-5 inline-flex h-10 items-center gap-2 text-sm">
          <input
            className="h-4 w-4 accent-primary"
            type="checkbox"
            checked={form.active}
            onChange={(event) => setForm({ ...form, active: event.target.checked })}
            disabled={busy}
          />
          Active account
        </label>
      </div>

      <Field label="Notes">
        <textarea
          className="field-input min-h-20 resize-y"
          value={form.notes}
          onChange={(event) => setForm({ ...form, notes: event.target.value })}
          disabled={busy}
        />
      </Field>
    </form>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="grid gap-1 text-sm">
      <span className="text-xs font-medium uppercase text-muted-foreground">{label}</span>
      {children}
    </label>
  );
}
