"use client";

// Route-segment error boundary: catches render/runtime errors so they don't
// white-screen the app.
export default function Error({ reset }: { error: Error; reset: () => void }) {
  return (
    <main className="mx-auto max-w-2xl p-8">
      <h1 className="mb-2 text-xl font-semibold">Something went wrong</h1>
      <p className="mb-4 text-sm text-neutral-600">An unexpected error occurred.</p>
      <button
        onClick={reset}
        className="rounded-md border border-neutral-300 px-3 py-1 hover:bg-neutral-100"
      >
        Try again
      </button>
    </main>
  );
}
