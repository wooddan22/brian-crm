import { useEffect, useState } from "react";
import { Building2, LogOut, Mail, RefreshCw, Search, Sparkles, UserCog, Users } from "lucide-react";
import { updateOwnProfile, type UpdateOwnProfileRequest, type UserDTO } from "./api/users";
import { useAuth } from "./auth/useAuth";
import { AcceptInviteView } from "./components/auth/AcceptInviteView";
import { AuthGate } from "./components/auth/AuthGate";
import { AdminSyncDevicesView } from "./components/sync-devices/AdminSyncDevicesView";
import { SyncDevicesView } from "./components/sync-devices/SyncDevicesView";
import { SelfProfilePanel } from "./components/user-management/SelfProfilePanel";
import { UserManagementView } from "./components/user-management/UserManagementView";
import { Button } from "./components/ui/button";
import { Card } from "./components/ui/card";

const metrics = [
  { label: "Organizations", value: "0", icon: Building2 },
  { label: "People", value: "0", icon: Users },
  { label: "Emails queued", value: "0", icon: Mail },
  { label: "AI states", value: "0", icon: Sparkles },
];

export function App() {
  if (window.location.pathname === "/accept-invite") {
    return <AcceptInviteView />;
  }

  return (
    <AuthGate>
      <AuthenticatedApp />
    </AuthGate>
  );
}

function AuthenticatedApp() {
  const { state, signOut } = useAuth();
  const authenticatedUser = state.status === "authenticated" ? state.user : undefined;
  const [currentUser, setCurrentUser] = useState<UserDTO | undefined>(authenticatedUser);
  const [profileError, setProfileError] = useState<string>();
  const [profileSaving, setProfileSaving] = useState(false);

  useEffect(() => {
    setCurrentUser(authenticatedUser);
  }, [authenticatedUser]);

  async function handleProfileSave(request: UpdateOwnProfileRequest) {
    setProfileSaving(true);
    setProfileError(undefined);
    try {
      const updated = await updateOwnProfile(request);
      setCurrentUser(updated);
    } catch (err) {
      setProfileError(errorMessage(err));
    } finally {
      setProfileSaving(false);
    }
  }

  if (!currentUser) {
    return null;
  }

  return (
    <main className="min-h-screen">
      <header className="border-b border-border bg-card">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-6 py-4">
          <div>
            <h1 className="text-xl font-semibold tracking-normal">Sales Deal Email</h1>
            <p className="text-sm text-muted-foreground">Email intelligence foundation</p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="secondary" aria-label="Search">
              <Search className="h-4 w-4" />
            </Button>
            <Button>
              <RefreshCw className="mr-2 h-4 w-4" />
              Sync
            </Button>
            <Button variant="secondary" onClick={() => void signOut()}>
              <LogOut className="mr-2 h-4 w-4" />
              Sign Out
            </Button>
          </div>
        </div>
      </header>

      <section className="mx-auto grid max-w-7xl gap-6 px-6 py-6">
        <div className="grid gap-4 md:grid-cols-4">
          {metrics.map((metric) => {
            const Icon = metric.icon;
            return (
              <Card key={metric.label} className="p-4">
                <div className="flex items-center justify-between">
                  <span className="text-sm text-muted-foreground">{metric.label}</span>
                  <Icon className="h-4 w-4 text-primary" />
                </div>
                <div className="mt-3 text-2xl font-semibold">{metric.value}</div>
              </Card>
            );
          })}
        </div>

        <div className="grid gap-4 lg:grid-cols-[1.3fr_0.7fr]">
          <Card className="p-5">
            <div className="mb-4 flex items-center justify-between">
              <h2 className="text-base font-semibold">Processing Queue</h2>
              <span className="rounded-sm bg-muted px-2 py-1 text-xs text-muted-foreground">empty</span>
            </div>
            <div className="rounded-md border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
              Synced emails will appear here before AI triage.
            </div>
          </Card>

          <Card className="p-5">
            <h2 className="mb-4 text-base font-semibold">Domain Model</h2>
            <div className="space-y-3 text-sm">
              <ModelRow label="Customer" value="Organization" />
              <ModelRow label="Lifecycle" value="Prospect, customer, lost" />
              <ModelRow label="Deals" value="Many per organization" />
              <ModelRow label="People" value="Independent, time-aware" />
              <ModelRow label="AI" value="OpenRouter-ready" />
            </div>
          </Card>
        </div>

        <div className="flex items-center gap-2 rounded-md border border-border bg-card p-3 text-sm text-muted-foreground">
          <UserCog className="h-4 w-4 text-primary" />
          <span className="min-w-0 truncate">
            Signed in as {currentUser.email} ({currentUser.role === "super_admin" ? "super admin" : "user"}).
          </span>
        </div>

        {currentUser.role === "super_admin" ? (
          <>
            <UserManagementView initialUsers={[currentUser]} invitations={[]} />
            <SyncDevicesView currentUser={currentUser} />
            <AdminSyncDevicesView />
          </>
        ) : (
          <>
            <SelfProfilePanel
              user={currentUser}
              busy={profileSaving}
              error={profileError}
              onSave={handleProfileSave}
            />
            <SyncDevicesView currentUser={currentUser} />
          </>
        )}
      </section>
    </main>
  );
}

function ModelRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-4 border-b border-border pb-2 last:border-b-0 last:pb-0">
      <span className="text-muted-foreground">{label}</span>
      <span className="text-right font-medium">{value}</span>
    </div>
  );
}

function errorMessage(err: unknown) {
  return err instanceof Error ? err.message : "Request failed";
}
