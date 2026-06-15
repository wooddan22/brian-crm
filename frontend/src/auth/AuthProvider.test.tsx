import "@testing-library/jest-dom/vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { requestJSON } from "../api/http";
import { App } from "../App";
import { AuthGate } from "../components/auth/AuthGate";
import { AcceptInviteView } from "../components/auth/AcceptInviteView";
import { AuthProvider, type AuthState } from "./AuthProvider";
import type { BrowserAuth } from "./cognito";

const user = {
  id: "user-1",
  email: "user@example.com",
  name: "Taylor User",
  company: "Acme",
  phone: "555-0142",
  notes: "",
  role: "user" as const,
  active: true,
};

const superAdmin = {
  ...user,
  id: "admin-1",
  email: "admin@example.com",
  role: "super_admin" as const,
};

function fakeAuth(overrides: Partial<BrowserAuth> = {}): BrowserAuth {
  return {
    signIn: vi.fn(),
    signOut: vi.fn(),
    getIdToken: vi.fn(async () => "id-token"),
    ...overrides,
  };
}

function renderWithAuth(ui: React.ReactElement, state: AuthState, auth = fakeAuth()) {
  return render(
    <AuthProvider auth={auth} initialState={state}>
      {ui}
    </AuthProvider>,
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
  window.sessionStorage.clear();
  window.history.replaceState({}, "", "/");
});

describe("frontend auth", () => {
  it("invokes Hosted UI sign-in through the auth adapter", async () => {
    const auth = fakeAuth();
    renderWithAuth(<AuthGate>app</AuthGate>, { status: "signed_out" }, auth);

    await userEvent.click(screen.getByRole("button", { name: /continue with cognito/i }));

    expect(auth.signIn).toHaveBeenCalledTimes(1);
  });

  it("sends bearer ID tokens through the API helper", async () => {
    const fetchMock = vi.fn(async () => new Response(JSON.stringify({ ok: true }), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);

    await requestJSON("/api/me", { getIdToken: async () => "id-token" });

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/me",
      expect.objectContaining({
        headers: expect.any(Headers),
      }),
    );
    const calls = fetchMock.mock.calls as unknown as Array<[string, RequestInit]>;
    const init = calls[0]?.[1];
    expect(init).toBeDefined();
    const headers = init?.headers as Headers;
    expect(headers.get("Authorization")).toBe("Bearer id-token");
  });

  it("renders signed-out state without preview role controls", () => {
    renderWithAuth(<AuthGate><App /></AuthGate>, { status: "signed_out" });

    expect(screen.queryByRole("button", { name: "Admin" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "User" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /continue with cognito/i })).toBeInTheDocument();
  });

  it("hides user management for active local users", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify({ devices: [] }), { status: 200 })),
    );
    renderWithAuth(<App />, { status: "authenticated", user });

    expect(screen.queryByText("User Management")).not.toBeInTheDocument();
    expect(screen.getByText("My Profile")).toBeInTheDocument();
    expect(await screen.findByText("No sync devices found.")).toBeInTheDocument();
  });

  it("shows user management for active local super admins", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify({ users: [superAdmin] }), { status: 200 })),
    );
    renderWithAuth(<App />, { status: "authenticated", user: superAdmin });

    expect(await screen.findByText("User Management")).toBeInTheDocument();
  });

  it("renders structured unprovisioned responses as access denied", () => {
    renderWithAuth(<AuthGate><App /></AuthGate>, {
      status: "unprovisioned",
      message: "Account is not provisioned.",
    });

    expect(screen.getByText(/account is not provisioned/i)).toBeInTheDocument();
  });

  it("stores invite token from the accept-invite route in sessionStorage", () => {
    window.history.pushState({}, "", "/accept-invite?token=invite-token");

    renderWithAuth(<AcceptInviteView />, { status: "signed_out" });

    expect(window.sessionStorage.getItem("pendingInviteToken")).toBe("invite-token");
  });

  it("submits invite acceptance profile fields without a password", async () => {
    const fetchMock = vi.fn(async () => new Response(JSON.stringify({ user }), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    window.sessionStorage.setItem("pendingInviteToken", "invite-token");
    renderWithAuth(<AcceptInviteView />, { status: "authenticated", user });

    await userEvent.type(screen.getByLabelText("Name"), "Taylor User");
    await userEvent.type(screen.getByLabelText("Phone"), "555-0142");
    await userEvent.type(screen.getByLabelText("Company"), "Acme");
    await userEvent.type(screen.getByLabelText("Notes"), "Ops owner");
    await userEvent.click(screen.getByRole("button", { name: /accept invite/i }));

    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    const calls = fetchMock.mock.calls as unknown as Array<[string, RequestInit]>;
    const init = calls[0]?.[1];
    expect(init).toBeDefined();
    const body = JSON.parse(init?.body as string) as Record<string, unknown>;
    expect(body).toMatchObject({
      token: "invite-token",
      name: "Taylor User",
      phone: "555-0142",
      company: "Acme",
      notes: "Ops owner",
    });
    expect(body).not.toHaveProperty("password");
  });
});
