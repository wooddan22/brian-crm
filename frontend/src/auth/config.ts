export type AuthConfig = {
  region: string;
  userPoolId: string;
  userPoolClientId: string;
  hostedUiDomain: string;
  redirectSignIn: string;
  redirectSignOut: string;
};

export function loadAuthConfig(): AuthConfig | null {
  const origin = window.location.origin;
  const env = ((import.meta as ImportMeta & { env?: Record<string, string | undefined> }).env ?? {});
  const config: AuthConfig = {
    region: env.VITE_COGNITO_REGION ?? "",
    userPoolId: env.VITE_COGNITO_USER_POOL_ID ?? "",
    userPoolClientId: env.VITE_COGNITO_USER_POOL_CLIENT_ID ?? "",
    hostedUiDomain: env.VITE_COGNITO_HOSTED_UI_DOMAIN ?? "",
    redirectSignIn: env.VITE_COGNITO_REDIRECT_SIGN_IN ?? origin,
    redirectSignOut: env.VITE_COGNITO_REDIRECT_SIGN_OUT ?? origin,
  };

  if (
    !config.region ||
    !config.userPoolId ||
    !config.userPoolClientId ||
    !config.hostedUiDomain ||
    !config.redirectSignIn ||
    !config.redirectSignOut
  ) {
    return null;
  }

  return config;
}
