type RequestOptions = Omit<RequestInit, "body"> & {
  body?: unknown;
  getIdToken?: () => Promise<string | null>;
};

let defaultIdTokenProvider: (() => Promise<string | null>) | undefined;

export class ApiError extends Error {
  status: number;
  code?: string;

  constructor(message: string, status: number, code?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

export function setDefaultIdTokenProvider(provider: (() => Promise<string | null>) | undefined) {
  defaultIdTokenProvider = provider;
}

export async function requestJSON<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set("Accept", "application/json");
  if (options.body !== undefined) {
    headers.set("Content-Type", "application/json");
  }
  const tokenProvider = options.getIdToken ?? defaultIdTokenProvider;
  const token = tokenProvider ? await tokenProvider() : null;
  if (token && !headers.has("Authorization")) {
    headers.set("Authorization", `Bearer ${token}`);
  }

  const response = await fetch(path, {
    ...options,
    headers,
    body: options.body === undefined ? undefined : JSON.stringify(options.body),
  });

  if (response.status === 204) {
    return undefined as T;
  }

  const text = await response.text();
  const data = parseResponse(text);

  if (!response.ok) {
    const error = extractError(data, response.statusText);
    throw new ApiError(error.message, response.status, error.code);
  }

  return data as T;
}

function parseResponse(text: string): unknown {
  if (text.trim() === "") {
    return undefined;
  }
  try {
    return JSON.parse(text) as unknown;
  } catch {
    return { error: text };
  }
}

function extractError(data: unknown, fallback: string): { message: string; code?: string } {
  if (data && typeof data === "object" && "error" in data) {
    const error = (data as { error?: unknown }).error;
    if (typeof error === "string" && error.trim() !== "") {
      const messageValue = (data as { message?: unknown }).message;
      const message = typeof messageValue === "string"
        ? messageValue
        : error;
      return { code: error, message };
    }
    if (error && typeof error === "object") {
      const code = (error as { code?: unknown }).code;
      const message = (error as { message?: unknown }).message;
      return {
        code: typeof code === "string" ? code : undefined,
        message: typeof message === "string" && message.trim() !== "" ? message : fallback || "Request failed",
      };
    }
  }
  return { message: fallback || "Request failed" };
}
