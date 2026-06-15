import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { Save } from "lucide-react";
import type { UpdateOwnProfileRequest, UserDTO } from "../../api/users";
import { Card } from "../ui/card";
import { Button } from "../ui/button";

export type SelfProfilePanelProps = {
  user: UserDTO;
  busy?: boolean;
  error?: string;
  onSave: (request: UpdateOwnProfileRequest) => Promise<void>;
};

export function SelfProfilePanel({ user, busy = false, error, onSave }: SelfProfilePanelProps) {
  const [form, setForm] = useState<UpdateOwnProfileRequest>({
    name: user.name,
    company: user.company,
    phone: user.phone,
    notes: user.notes,
  });

  useEffect(() => {
    setForm({
      name: user.name,
      company: user.company,
      phone: user.phone,
      notes: user.notes,
    });
  }, [user]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await onSave(form);
  }

  return (
    <section className="grid gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold">My Profile</h2>
          <p className="text-sm text-muted-foreground">{user.email}</p>
        </div>
        <span className="rounded-sm bg-muted px-2 py-1 text-xs font-medium text-muted-foreground">
          {user.active ? "active" : "disabled"}
        </span>
      </div>

      <Card className="p-5">
        <form className="grid gap-4" onSubmit={handleSubmit}>
          {error ? (
            <div className="danger-message">
              {error}
            </div>
          ) : null}

          <div className="grid gap-3 md:grid-cols-2">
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
          </div>

          <Field label="Notes">
            <textarea
              className="field-input min-h-24 resize-y"
              value={form.notes}
              onChange={(event) => setForm({ ...form, notes: event.target.value })}
              disabled={busy}
            />
          </Field>

          <div className="flex justify-end">
            <Button type="submit" disabled={busy}>
              <Save className="mr-2 h-4 w-4" />
              {busy ? "Saving" : "Save Profile"}
            </Button>
          </div>
        </form>
      </Card>
    </section>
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
