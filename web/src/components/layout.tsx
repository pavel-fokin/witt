import { Outlet } from "react-router";
import { useDesktop } from "../hooks/use-desktop";
import { PageError } from "../pages/page-error";
import { Sidebar } from "./sidebar";

/** The page with a column on the left from md up. Below md what is in the column has a screen of its own. */
export function Layout({ aside, children }: { aside: React.ReactNode; children: React.ReactNode }) {
  const desktop = useDesktop();

  return (
    <div className="flex min-h-dvh flex-col md:flex-row">
      {desktop && <aside className="sticky top-0 h-dvh w-72 flex-none border-r border-border">{aside}</aside>}
      <main className="flex min-w-0 flex-1 flex-col">{children}</main>
    </div>
  );
}

export const NotesLayout = () => (
  <Layout aside={<Sidebar />}>
    <Outlet />
  </Layout>
);

/** Stands in for a layout whose own data did not load. */
export const LayoutError = () => (
  <Layout aside={<Sidebar />}>
    <PageError />
  </Layout>
);
