// Thin client for the Go API. Calls go to /api/* which the Next dev server (and
// the prod rewrite) proxy to the service, keeping the session cookie same-origin.
const BASE = "/api";

export class ApiError extends Error {
  constructor(
    public status: number, // 0 = network/transport failure
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export type User = { id: string; email: string; role: string };
export type Link = { slug: string; target: string; created_at: string };

async function req<T>(path: string, opts: { method?: string; body?: unknown } = {}): Promise<T> {
  let res: Response;
  try {
    res = await fetch(BASE + path, {
      method: opts.method ?? "GET",
      credentials: "include",
      // Only declare a JSON body when we're actually sending one.
      headers: opts.body === undefined ? undefined : { "Content-Type": "application/json" },
      body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    });
  } catch {
    // fetch rejects on DNS/connection failure — normalize to one error type.
    throw new ApiError(0, "network error");
  }

  if (!res.ok) {
    // The Go API returns short plain-text errors; an HTML body means an infra
    // failure (e.g. a 502 from the proxy) — don't paint that into the UI.
    let message = res.statusText;
    if (!(res.headers.get("content-type") ?? "").includes("text/html")) {
      const text = (await res.text()).trim();
      if (text && text.length <= 200) message = text;
    }
    throw new ApiError(res.status, message);
  }

  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export const api = {
  signup: (email: string, password: string) =>
    req<User>("/auth/signup", { method: "POST", body: { email, password } }),
  login: (email: string, password: string) =>
    req<User>("/auth/login", { method: "POST", body: { email, password } }),
  logout: () => req<void>("/auth/logout", { method: "POST" }),
  me: () => req<User>("/auth/me"),
  listLinks: () => req<Link[]>("/links"),
  createLink: (target: string) => req<Link>("/links", { method: "POST", body: { target } }),
};
