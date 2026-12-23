import { Outlet } from "react-router";
import { useDesktop } from "../hooks/use-desktop";
import { PanelContext, PanelDialog, PanelContent, usePanelState } from "./panel";
import { Sidebar } from "./sidebar";

/**
 * The page with the column of notes on the left from md up, and left of it the panel while it is docked. Below md the
 * notes have a screen of their own.
 */
export function NotesLayout() {
  const desktop = useDesktop();
  const panel = usePanelState();

  return (
    <PanelContext value={panel}>
      <div data-docked={panel.docked || undefined} className="flex min-h-dvh flex-col md:flex-row">
        {panel.docked && (
          <div className="sticky top-0 h-dvh w-54 flex-none border-r border-border">
            <PanelContent />
          </div>
        )}
        {desktop && (
          <aside className="sticky top-0 h-dvh w-72 flex-none border-r border-border">
            <Sidebar />
          </aside>
        )}
        <main className="flex min-w-0 flex-1 flex-col">
          <Outlet />
        </main>
      </div>
      <PanelDialog />
    </PanelContext>
  );
}
