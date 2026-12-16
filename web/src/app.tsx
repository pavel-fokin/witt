import { Outlet, ScrollRestoration, useRouteError } from "react-router";
import { Sidebar } from "./components/sidebar";
import { LoadError } from "./components/load-error";
import { SearchProvider } from "./components/search";
import { useAutoRevalidate } from "./hooks/use-auto-revalidate";

export default function App() {
  // Agents change notes while the page is open.
  useAutoRevalidate(5000);

  return (
    <SearchProvider>
      <div className="flex min-h-dvh flex-col md:flex-row">
        <Sidebar />
        <main className="flex min-w-0 flex-1 flex-col">
          <Outlet />
        </main>
      </div>
      <ScrollRestoration />
    </SearchProvider>
  );
}

/** Stands in for the whole page when even the list could not load; the sidebar is not there to keep. */
export function RootError() {
  useAutoRevalidate(5000);

  return (
    <main className="mx-auto w-full max-w-3xl px-4 py-8 md:px-6">
      <LoadError error={useRouteError()} />
    </main>
  );
}
