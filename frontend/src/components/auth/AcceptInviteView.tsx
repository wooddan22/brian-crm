import { LogIn, Save } from "lucide-react";
import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { acceptInvite } from "../../api/users";
import { useAuth } from "../../auth/useAuth";
import { Button } from "../ui/button";
import { Card } from "../ui/card";

export function AcceptInviteView() {
  const { state, signIn } = useAuth();
  const [message, setMessage] = useState<string>();
  const [error, setError] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [form, setForm] = useState({
    name: "",
    company: "",
    phone: "",
    notes: "",
  });

  useEffect(() => {
    const url = new URL(window.location.href);
    const token = url.searchParams.get("token");
    if (token) {
      window.sessionStorage.setItem("pendingInviteToken", token);
      url.searchParams.delete("token");
      window.history.replaceState({}, "", `${url.pathname}${url.search}${url.hash}`);
    }
  }, []);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);
    setError(undefined);
    setMessage(undefined);
    try {
      const token = window.sessionStorage.getItem("pendingInviteToken") ?? "";
      if (!token) {
        throw new Error("Invite token is missing.");
      }
      await acceptInvite({
        token,
        ...form,
      });
      window.sessionStorage.removeItem("pendingInviteToken");
      setMessage("Invite accepted.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Invite acceptance failed.");
    } finally {
      setSaving(false);
    }
  }

  if (state.status === "signed_out") {
    return (
      <main className="grid min-h-screen place-items-center px-6">
        <Card className="w-full max-w-md p-6">
          <h1 className="text-lg font-semibold">Accept invite</h1>
          <p className="mt-2 text-sm text-muted-foreground">Sign in before completing your profile.</p>
          <Button className="mt-5 w-full" onClick={() => void signIn()}>
            <LogIn className="mr-2 h-4 w-4" />
            Continue with Cognito
          </Button>
        </Card>
      </main>
    );
  }

  if (state.status === "loading") {
    return <main className="grid min-h-screen place-items-center px-6">Loading account...</main>;
  }

  if (state.status !== "authenticated") {
    return (
      <main className="grid min-h-screen place-items-center px-6">
        <Card className="w-full max-w-md p-6">
          <h1 className="text-lg font-semibold">Access denied</h1>
          <p className="mt-2 text-sm text-muted-foreground">{state.message}</p>
        </Card>
      </main>
    );
  }

  return (
    <main className="min-h-screen px-6 py-8">
      <Card className="mx-auto max-w-xl p-6">
        <h1 className="text-lg font-semibold">Complete invite</h1>
        <p className="mt-1 text-sm text-muted-foreground">{state.user.email}</p>
        <form className="mt-4 grid gap-3" onSubmit={handleSubmit}>
          {error ? <div className="danger-message">{error}</div> : null}
          {message ? (
            <div className="rounded-md border border-primary/30 bg-primary/10 p-3 text-sm text-primary">
              {message}
            </div>
          ) : null}
          <Field label="Name">
            <input
              aria-label="Name"
              className="field-input"
              required
              value={form.name}
              onChange={(event) => setForm({ ...form, name: event.target.value })}
            />
          </Field>
          <Field label="Phone">
            <input
              aria-label="Phone"
              className="field-input"
              required
              value={form.phone}
              onChange={(event) => setForm({ ...form, phone: event.target.value })}
            />
          </Field>
          <Field label="Company">
            <input
              aria-label="Company"
              className="field-input"
              value={form.company}
              onChange={(event) => setForm({ ...form, company: event.target.value })}
            />
          </Field>
          <Field label="Notes">
            <textarea
              aria-label="Notes"
              className="field-input min-h-24"
              value={form.notes}
              onChange={(event) => setForm({ ...form, notes: event.target.value })}
            />
          </Field>
          <Button type="submit" disabled={saving}>
            <Save className="mr-2 h-4 w-4" />
            {saving ? "Accepting" : "Accept Invite"}
          </Button>
        </form>
      </Card>
    </main>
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
