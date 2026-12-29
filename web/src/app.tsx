import { useEffect } from "react";
import { Outlet, ScrollRestoration, useRouteError } from "react-router";
import { KeyboardField } from "./components/keyboard-field";
import { LoadError } from "./components/load-error";
import { SearchProvider } from "./components/search";
import { ChoiceOnArrival, FilterProvider } from "./components/tag-filter";
import { useAutoRevalidate } from "./hooks/use-auto-revalidate";
import { useRoot } from "./loaders";
import { startCounting } from "./seen";

export default function App() {
  // Agents change notes while the page is open.
  useAutoRevalidate(5000);

  const { notes } = useRoot();
  useEffect(() => startCounting(notes), [notes]);

  return (
    <SearchProvider>
      <FilterProvider>
        <Outlet />
        {/* A list is at one place however the person comes back to it. */}
        <ScrollRestoration getKey={({ pathname, search, key }) => (pathname === "/" ? pathname + search : key)} />
        <ChoiceOnArrival />
        <KeyboardField />
      </FilterProvider>
    </SearchProvider>
  );
}

/** Stands in for the whole page when even the list could not load; the panel is not there to keep. */
export function RootError() {
  useAutoRevalidate(5000);

  return (
    <main className="mx-auto w-full max-w-3xl px-4 py-8 md:px-6">
      <LoadError error={useRouteError()} />
    </main>
  );
}
