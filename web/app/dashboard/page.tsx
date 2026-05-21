"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { api, ApiError, type Link, type User } from "@/lib/api";

const SHORT_BASE = process.env.NEXT_PUBLIC_SHORT_BASE ?? "http://localhost:8080";

export default function DashboardPage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [links, setLinks] = useState<Link[]>([]);
  const [target, setTarget] = useState("");
  const [formError, setFormError] = useState("");
  const [loadError, setLoadError] = useState("");
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let active = true; // guard against StrictMode double-invoke + setState-after-unmount
    setLoading(true);
    setLoadError("");
    (async () => {
      try {
        const [u, ls] = await Promise.all([api.me(), api.listLinks()]);
        if (!active) return;
        setUser(u);
        setLinks(ls);
      } catch (err) {
        if (!active) return;
        if (err instanceof ApiError && err.status === 401) {
          router.replace("/login");
          return;
        }
        setLoadError("Couldn't load your links.");
      } finally {
        if (active) setLoading(false);
      }
    })();
    return () => {
      active = false;
    };
  }, [router, reloadKey]);

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    setFormError("");
    setCreating(true);
    try {
      const link = await api.createLink(target);
      setLinks((prev) => [link, ...prev]);
      setTarget("");
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : "Failed to create");
    } finally {
      setCreating(false);
    }
  }

  async function onLogout() {
    await api.logout();
    router.replace("/login");
  }

  if (loading) return <main className="p-8 text-neutral-500">Loading…</main>;

  if (loadError) {
    return (
      <main className="mx-auto max-w-2xl p-8">
        <p role="alert" className="mb-4 text-sm text-red-600">
          {loadError}
        </p>
        <button
          onClick={() => setReloadKey((k) => k + 1)}
          className="rounded-md border border-neutral-300 px-3 py-1 hover:bg-neutral-100"
        >
          Retry
        </button>
      </main>
    );
  }

  return (
    <main className="mx-auto max-w-2xl p-8">
      <header className="mb-8 flex items-center justify-between">
        <h1 className="text-2xl font-semibold">Linklytics</h1>
        <div className="flex items-center gap-4 text-sm text-neutral-600">
          <span>{user?.email}</span>
          <button
            onClick={onLogout}
            className="rounded-md border border-neutral-300 px-3 py-1 hover:bg-neutral-100"
          >
            Log out
          </button>
        </div>
      </header>

      <form onSubmit={onCreate} className="mb-6 flex gap-2">
        <label htmlFor="target" className="sr-only">
          Destination URL
        </label>
        <input
          id="target"
          name="target"
          type="url"
          required
          placeholder="https://example.com/a-long-url"
          value={target}
          onChange={(e) => setTarget(e.target.value)}
          aria-describedby={formError ? "form-error" : undefined}
          className="flex-1 rounded-md border border-neutral-300 px-3 py-2"
        />
        <button
          type="submit"
          disabled={creating}
          aria-busy={creating}
          className="rounded-md bg-neutral-900 px-4 py-2 text-white hover:bg-neutral-700 disabled:opacity-50"
        >
          {creating ? "…" : "Shorten"}
        </button>
      </form>
      {formError && (
        <p id="form-error" role="alert" className="mb-4 text-sm text-red-600">
          {formError}
        </p>
      )}

      <ul className="divide-y divide-neutral-200 rounded-md border border-neutral-200 bg-white">
        {links.length === 0 && <li className="p-4 text-sm text-neutral-500">No links yet.</li>}
        {links.map((l) => (
          <li key={l.slug} className="flex items-center justify-between gap-4 p-4">
            <div className="min-w-0">
              <a
                href={`${SHORT_BASE}/r/${l.slug}`}
                target="_blank"
                rel="noopener noreferrer"
                className="font-medium text-blue-600 hover:underline"
              >
                {SHORT_BASE.replace(/^https?:\/\//, "")}/r/{l.slug}
              </a>
              <p className="truncate text-sm text-neutral-500">{l.target}</p>
            </div>
          </li>
        ))}
      </ul>
    </main>
  );
}
