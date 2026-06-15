import "@testing-library/jest-dom/vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "../../App";
import { AuthProvider, type AuthState } from "../../auth/AuthProvider";
import type { BrowserAuth } from "../../auth/cognito";
import type { UserDTO } from "../../api/users";

const user: UserDTO = {
  id: "user-1",
  email: "user@example.com",
  name: "Taylor User",
  company: "Acme",
  phone: "555-0142",
  notes: "",
  role: "user",
  active: true,
};

const superAdmin: UserDTO = {
  ...user,
  id: "admin-1",
  email: "admin@example.com",
  role: "super_admin",
};

function fakeAuth(): BrowserAuth {
  return {
    signIn: vi.fn(),
    signOut: vi.fn(),
    getIdToken: vi.fn(async () => "id-token"),
  };
}

function renderApp(state: AuthState) {
  return render(
    <AuthProvider auth={fakeAuth()} initialState={state}>
      <App />
    </AuthProvider>,
  );
}

function json(data: unknown, status = 200) {
  return new Response(JSON.stringify(data), { status });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("sync device management", () => {
  it("loads own devices for active users", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        if (String(input) === "/api/sync-devices") {
          return json({
            devices: [
              {
                id: "device-1",
                name: "MacBook Pro",
                hostname: "taylor-mbp",
                platform: "macOS 15",
                app_version: "1.4.0",
                created_at: "2026-06-01T10:00:00Z",
                last_used_at: "2026-06-10T15:30:00Z",
              },
            ],
          });
        }
        return json({});
      }),
    );

    renderApp({ status: "authenticated", user });

    expect(await screen.findByText("MacBook Pro")).toBeInTheDocument();
    expect(screen.getByText("taylor-mbp")).toBeInTheDocument();
    expect(screen.getByText("macOS 15")).toBeInTheDocument();
    expect(screen.getByText("1.4.0")).toBeInTheDocument();
  });

  it("creates a pairing code for active users and shows it once", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input) === "/api/sync-devices" && !init?.method) {
        return json({ devices: [] });
      }
      if (String(input) === "/api/sync-devices/pairing-codes") {
        return json({
          pairing_code: {
            id: "code-1",
            code: "PAIR-123456",
            expires_at: "2026-06-11T18:00:00Z",
          },
        }, 201);
      }
      return json({});
    });
    vi.stubGlobal("fetch", fetchMock);

    renderApp({ status: "authenticated", user });

    await userEvent.click(await screen.findByRole("button", { name: /create pairing code/i }));

    expect(await screen.findByText("PAIR-123456")).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/sync-devices/pairing-codes",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("revokes own devices for active users", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input) === "/api/sync-devices" && !init?.method) {
        return json({
          devices: [{ id: "device-1", name: "MacBook Pro", hostname: "taylor-mbp" }],
        });
      }
      if (String(input) === "/api/sync-devices/device-1" && init?.method === "DELETE") {
        return new Response(null, { status: 204 });
      }
      return json({});
    });
    vi.stubGlobal("fetch", fetchMock);

    renderApp({ status: "authenticated", user });

    await userEvent.click(await screen.findByRole("button", { name: /revoke macbook pro/i }));

    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/sync-devices/device-1",
        expect.objectContaining({ method: "DELETE" }),
      ),
    );
  });

  it("does not show all-device admin controls to normal users", () => {
    vi.stubGlobal("fetch", vi.fn(async () => json({ devices: [] })));

    renderApp({ status: "authenticated", user });

    expect(screen.queryByText("All Sync Devices")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /refresh all devices/i })).not.toBeInTheDocument();
  });

  it("loads all devices for super admins", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        if (String(input) === "/api/users") {
          return json({ users: [superAdmin] });
        }
        if (String(input) === "/api/admin/sync-devices") {
          return json({
            devices: [
              {
                id: "device-2",
                user_id: "user-2",
                name: "Design Workstation",
                hostname: "design-01",
                platform: "macOS 15",
                app_version: "1.4.0",
              },
            ],
          });
        }
        return json({});
      }),
    );

    renderApp({ status: "authenticated", user: superAdmin });

    const adminRegion = await screen.findByRole("region", { name: /all sync devices/i });
    expect(await within(adminRegion).findByText("Design Workstation")).toBeInTheDocument();
    expect(within(adminRegion).getByText("design-01")).toBeInTheDocument();
  });

  it("revokes any listed device for super admins", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input) === "/api/users") {
        return json({ users: [superAdmin] });
      }
      if (String(input) === "/api/admin/sync-devices" && !init?.method) {
        return json({
          devices: [{ id: "device-2", name: "Design Workstation", hostname: "design-01" }],
        });
      }
      if (String(input) === "/api/admin/sync-devices/device-2" && init?.method === "DELETE") {
        return new Response(null, { status: 204 });
      }
      return json({});
    });
    vi.stubGlobal("fetch", fetchMock);

    renderApp({ status: "authenticated", user: superAdmin });

    await userEvent.click(await screen.findByRole("button", { name: /revoke design workstation/i }));

    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/admin/sync-devices/device-2",
        expect.objectContaining({ method: "DELETE" }),
      ),
    );
  });
});
