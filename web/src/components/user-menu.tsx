import { useEffect, useId, useState } from "react";
import { check, chevron, Icon, user } from "./icon";
import { Menu, MenuItem } from "./ui/menu";

const themeLabels = { dark: "Dark", light: "Light" } as const;
type Theme = keyof typeof themeLabels;

const themes: Theme[] = ["dark", "light"];

function readTheme(): Theme {
  return document.documentElement.dataset.theme === "light" ? "light" : "dark";
}

function applyTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme;
}

function useTheme(): [Theme, (next: Theme) => void] {
  const [theme, setTheme] = useState<Theme>(readTheme);

  // Another tab of witt changed the theme.
  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.key !== "theme" && event.key !== null) return;

      const next: Theme = event.newValue === "light" ? "light" : "dark";
      applyTheme(next);
      setTheme(next);
    };

    window.addEventListener("storage", onStorage);

    return () => window.removeEventListener("storage", onStorage);
  }, []);

  const update = (next: Theme) => {
    applyTheme(next);
    setTheme(next);

    try {
      localStorage.setItem("theme", next);
    } catch {
      // Theme still applies in-memory when site storage is blocked.
    }
  };

  return [theme, update];
}

export function UserMenu({ username }: { username: string }) {
  const [theme, setTheme] = useTheme();

  return (
    <Menu
      label="User menu"
      trigger={(props) => (
        <button
          {...props}
          type="button"
          className="flex h-11 w-full cursor-pointer items-center gap-2 rounded-md px-3 text-sm text-muted hover:bg-border/50 hover:text-text aria-expanded:bg-border/50 aria-expanded:text-text pointer-fine:h-8"
        >
          <Icon d={user} />
          <span className="min-w-0 flex-1 truncate text-left">{username}</span>
          <Icon d={chevron} className="size-4 -rotate-90" />
        </button>
      )}
    >
      <ThemeGroup theme={theme} onSelect={setTheme} />
    </Menu>
  );
}

function ThemeGroup({ theme, onSelect }: { theme: Theme; onSelect: (next: Theme) => void }) {
  const labelId = useId();

  return (
    <div role="group" aria-labelledby={labelId}>
      <div id={labelId} className="px-3 py-1 text-sm text-faint">
        Theme
      </div>
      {themes.map((choice) => (
        <MenuItem key={choice} role="menuitemradio" aria-checked={choice === theme} onClick={() => onSelect(choice)}>
          <span className="flex w-full items-center justify-between gap-2">
            {themeLabels[choice]}
            {choice === theme && <Icon d={check} />}
          </span>
        </MenuItem>
      ))}
    </div>
  );
}
