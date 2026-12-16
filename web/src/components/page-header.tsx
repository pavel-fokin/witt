import { useDesktop } from "../hooks/use-desktop";
import { NavigationDrawer } from "./sidebar";

/** The bar at the top of every page: the drawer below md and what can be done to the page. The title only names the tab. */
export function PageHeader({ title, actions }: { title: string; actions?: React.ReactNode }) {
  const desktop = useDesktop();

  return (
    <header className="sticky top-0 z-10 flex h-15 items-center gap-1 bg-bg px-2 md:px-6">
      <title>{`${title} · witt`}</title>
      {!desktop && <NavigationDrawer />}
      {actions && <div className="ml-auto flex items-center gap-1">{actions}</div>}
    </header>
  );
}

/** The column of a page's content: 640px of text from md up, centred in what the sidebar leaves. */
export const column = "mx-auto w-full max-w-[43rem] px-4 pt-3 pb-16 md:px-6";

/** The heading of a page that shows no note. */
export function PageTitle({ children }: { children: React.ReactNode }) {
  return <h1 className="text-2xl font-semibold tracking-tight">{children}</h1>;
}
