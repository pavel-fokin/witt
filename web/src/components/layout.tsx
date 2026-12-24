import { Outlet } from "react-router";
import { PanelContext, PanelDialog, PanelDock, usePanelState } from "./panel";

/** The page and, left of it from md up, the panel while it is docked. */
export function NotesLayout() {
  const panel = usePanelState();

  return (
    <PanelContext value={panel}>
      <div data-docked={panel.docked || undefined} className="flex min-h-dvh flex-col md:flex-row">
        <PanelDock />
        <main className="flex min-w-0 flex-1 flex-col">
          <Outlet />
        </main>
      </div>
      <PanelDialog />
    </PanelContext>
  );
}
