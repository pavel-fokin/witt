import { useDesktop } from "../hooks/use-desktop";
import { NavigationDrawer } from "./sidebar";

/** The bar at the top of every page: the drawer below md, the page's title and what can be done to the page. */
export function PageHeader({ title, actions }: { title: string; actions?: React.ReactNode }) {
  const desktop = useDesktop();

  return (
    <header className="sticky top-0 z-10 flex h-15 items-center gap-1 border-b border-border bg-bg px-2 md:px-6">
      {/* The title also names the tab. */}
      <title>{`${title} · witt`}</title>
      {!desktop && <NavigationDrawer />}
      <h1 className="min-w-0 flex-1 truncate px-2 text-base md:px-0">{title}</h1>
      {actions && <div className="flex flex-none items-center gap-1">{actions}</div>}
    </header>
  );
}

/** The column of a page's content: readable line length, centred in what the sidebar leaves. */
export const column = "mx-auto w-full max-w-3xl px-4 py-8 md:px-6";
