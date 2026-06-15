import { Amplify } from "aws-amplify";
import { fetchAuthSession, signInWithRedirect, signOut as amplifySignOut } from "aws-amplify/auth";
import type { AuthConfig } from "./config";

export interface BrowserAuth {
  signIn(): Promise<void>;
  signOut(): Promise<void>;
  getIdToken(): Promise<string | null>;
}

export function createCognitoBrowserAuth(config: AuthConfig): BrowserAuth {
  Amplify.configure({
    Auth: {
      Cognito: {
        userPoolId: config.userPoolId,
        userPoolClientId: config.userPoolClientId,
        loginWith: {
          oauth: {
            domain: config.hostedUiDomain,
            scopes: ["openid", "email"],
            redirectSignIn: [config.redirectSignIn],
            redirectSignOut: [config.redirectSignOut],
            responseType: "code",
          },
        },
      },
    },
  });

  return {
    async signIn() {
      await signInWithRedirect();
    },
    async signOut() {
      await amplifySignOut();
    },
    async getIdToken() {
      const session = await fetchAuthSession();
      return session.tokens?.idToken?.toString() ?? null;
    },
  };
}

export function createUnavailableBrowserAuth(message = "Authentication is not configured."): BrowserAuth {
  return {
    async signIn() {
      throw new Error(message);
    },
    async signOut() {
      return;
    },
    async getIdToken() {
      return null;
    },
  };
}
