import { useId, useRef, useState } from "react";
import { Link } from "react-router";
import type { Handover } from "../hooks/use-handover";
import { check, chevron, Icon, user } from "./icon";

const themes = { dark: "Dark", light: "Light" } as const;
type Theme = keyof typeof themes;

export const row = "flex h-11 w-full cursor-pointer items-center gap-2 rounded-md px-3 text-base hover:bg-border/50 active:bg-border/50 pointer-coarse:[&>svg]:size-5 pointer-fine:h-8 pointer-fine:text-sm";

/** The button at the bottom of the panel, and the menu that it opens above itself. */
/** `signOut` is whether the page is a signed-in session: the desktop app has none, and no settings, which are those of an account. */
export function UserMenu({ username, signOut }: { username: string; signOut: boolean }) {
  const id = useId();
  const menu = useRef<HTMLDivElement>(null);
  const [theme, setTheme] = useState<Theme>(document.documentElement.dataset.theme === "light" ? "light" : "dark");

  const choose = (next: Theme) => {
    document.documentElement.dataset.theme = next;
    setTheme(next);

    try {
      localStorage.setItem("theme", next);
    } catch {
      // The theme still applies until a reload when site storage is blocked.
    }
  };

  return (
    <>
      <button type="button" popoverTarget={id} className={`${row} text-muted hover:text-text`}>
        <Icon d={user} />
        <span className="min-w-0 flex-1 truncate text-left">{username}</span>
        <Icon d={chevron} className="size-4 -rotate-90" />
      </button>
      {/* The button is always in the same corner, so the menu needs no placing beside it. */}
      <div
        ref={menu}
        id={id}
        popover="auto"
        role="group"
        aria-label="Theme"
        className="fixed inset-auto bottom-[calc(max(env(safe-area-inset-bottom),0.75rem)+3.25rem)] left-3 w-56 rounded-md border border-border bg-surface p-1 text-text pointer-fine:bottom-[calc(max(env(safe-area-inset-bottom),0.75rem)+2.5rem)]"
      >
        <p className="px-3 py-1 text-sm text-faint">Theme</p>
        {(Object.keys(themes) as Theme[]).map((choice) => (
          <button
            key={choice}
            type="button"
            popoverTarget={id}
            popoverTargetAction="hide"
            aria-pressed={choice === theme}
            onClick={() => choose(choice)}
            className={`${row} justify-between`}
          >
            {themes[choice]}
            {choice === theme && <Icon d={check} />}
          </button>
        ))}
        {signOut && (
          <div className="mt-1 border-t border-border pt-1">
            <Link to="/settings/access" state={{ fromPanel: true } satisfies Handover} onClick={() => menu.current!.hidePopover()} className={row}>
              Settings
            </Link>
            <form method="post" action="/logout">
              <button type="submit" className={row}>
                Sign out
              </button>
            </form>
          </div>
        )}
      </div>
    </>
  );
}
