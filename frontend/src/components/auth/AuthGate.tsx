import { LogIn } from "lucide-react";
import type { ReactNode } from "react";
import { useAuth } from "../../auth/useAuth";
import { Button } from "../ui/button";
import { Card } from "../ui/card";

export function AuthGate({ children }: { children: ReactNode }) {
  const { state, signIn } = useAuth();

  if (state.status === "loading") {
    return (
      <main className="grid min-h-screen place-items-center px-6">
        <Card className="w-full max-w-md p-6 text-center text-sm text-muted-foreground">
          Loading account...
        </Card>
      </main>
    );
  }

  if (state.status === "signed_out") {
    return (
      <main className="grid min-h-screen place-items-center px-6">
        <Card className="w-full max-w-md p-6">
          <h1 className="text-lg font-semibold">Sales Deal Email</h1>
          <p className="mt-2 text-sm text-muted-foreground">Sign in with your company account.</p>
          <Button className="mt-5 w-full" onClick={() => void signIn()}>
            <LogIn className="mr-2 h-4 w-4" />
            Continue with Cognito
          </Button>
        </Card>
      </main>
    );
  }

  if (state.status === "unprovisioned" || state.status === "config_error") {
    return (
      <main className="grid min-h-screen place-items-center px-6">
        <Card className="w-full max-w-md p-6">
          <h1 className="text-lg font-semibold">Access denied</h1>
          <p className="mt-2 text-sm text-muted-foreground">{state.message}</p>
        </Card>
      </main>
    );
  }

  return <>{children}</>;
}
