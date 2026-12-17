import { Outlet } from "react-router";
import { useDesktop } from "../hooks/use-desktop";
import { Sidebar } from "./sidebar";

/** The page with the column of notes on the left from md up. Below md the notes have a screen of their own. */
export function NotesLayout() {
  const desktop = useDesktop();

  return (
    <div className="flex min-h-dvh flex-col md:flex-row">
      {desktop && (
        <aside className="sticky top-0 h-dvh w-72 flex-none border-r border-border">
          <Sidebar />
        </aside>
      )}
      <main className="flex min-w-0 flex-1 flex-col">
        <Outlet />
      </main>
    </div>
  );
}
