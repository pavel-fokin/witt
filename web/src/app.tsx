import { Outlet, ScrollRestoration, useRevalidator } from "react-router";
import { Sidebar } from "./components/sidebar";
import { buttonClass } from "./components/ui/button";
import { useAutoRevalidate } from "./hooks/use-auto-revalidate";

export default function App() {
  // Agents change notes while the page is open.
  useAutoRevalidate(5000);

  return (
    <>
      <div className="flex min-h-dvh flex-col md:flex-row">
        <Sidebar />
        <main className="flex min-w-0 flex-1 flex-col">
          <Outlet />
        </main>
      </div>
      <ScrollRestoration />
    </>
  );
}

/** Stands in for the whole page when even the list could not load; the sidebar is not there to keep. */
export function RootError() {
  useAutoRevalidate(5000);

  return (
    <main className="mx-auto w-full max-w-3xl px-4 py-8 md:px-6">
      <Unreachable />
    </main>
  );
}

/** The message for a server that does not answer, and a button to ask again. Polling also tries again by itself. */
export function Unreachable() {
  const revalidator = useRevalidator();

  return (
    <div className="flex flex-col items-start gap-4">
      <p className="text-muted">Cannot reach the server.</p>
      <button
        type="button"
        disabled={revalidator.state !== "idle"}
        onClick={() => revalidator.revalidate()}
        className={buttonClass("secondary")}
      >
        Retry
      </button>
    </div>
  );
}
