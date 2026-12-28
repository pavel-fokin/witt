import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useRevalidator } from "react-router";
import { createView, deleteView, sayWhy, updateView, type SavedView } from "../api";
import { moveFocus } from "../focus";
import { untagged } from "../lists";
import { useRoot } from "../loaders";
import { ellipsis, Icon } from "./icon";
import { listColumn, NewNoteLink } from "./page-header";
import { focusHeading } from "./page-heading";
import { countNotes, NoteCount, useFilter, useListAddress, useViews, withTags } from "./tag-filter";
import { Toast, type Notice } from "./toast";
import { Button, buttonClass } from "./ui/button";
import { dialogClass } from "./ui/dialog";
import { IconButton, headerIconClass } from "./ui/icon-button";
import { Menu } from "./ui/menu";

/** For a row of buttons of which a poll can take away the one that has the focus: the heading then gets it. */
function useKeptFocus() {
  const focused = useRef(false);

  // React says nothing of a blur that it causes itself.
  useLayoutEffect(() => {
    if (!focused.current || document.activeElement !== document.body) return;

    focused.current = false;
    focusHeading();
  });

  return { onFocus: () => void (focused.current = true), onBlur: () => void (focused.current = false) };
}

/** The views inside the one that the person is in. It scrolls away with the list, and stays while they go from one to another. */
export function ViewRow() {
  const { notes } = useRoot();
  const { choose } = useFilter();
  const { parent, inside, current } = useViews();
  const row = useRef<HTMLDivElement>(null);
  const keepsFocus = useKeptFocus();

  // The current one is in sight, also after a visit to a note.
  useLayoutEffect(() => {
    const shown = row.current?.querySelector("[aria-current]")?.getBoundingClientRect();
    if (!shown) return;

    const { left, right } = row.current!.getBoundingClientRect();
    row.current!.scrollLeft += Math.min(shown.left - left, 0) + Math.max(shown.right - right, 0);
  }, [current?.id]);

  if (!parent || inside.length === 0) return null;

  // The tags of the parent first: they keep the person in it, and its chips where they are.
  const open = (view: SavedView) => choose([...new Set([...parent.tags, ...view.tags])]);

  const button = (view: SavedView, label: React.ReactNode) => (
    <button key={view.id} type="button" aria-current={view === current || undefined} onClick={() => open(view)} className={viewLook}>
      {label}
    </button>
  );

  return (
    // The row is relative, so that its sr-only texts scroll in it and do not stretch the page.
    <div className={listColumn}>
      <div ref={row} {...keepsFocus} role="group" aria-label={`Views in ${parent.name}`} className="relative flex gap-5 overflow-x-auto px-4 [scrollbar-width:none] md:px-3">
        {button(parent, "All")}
        {inside.map((view) =>
          button(
            view,
            <>
              {view.name}{" "}
              <span className="ml-0.5 text-xs font-normal text-faint tabular-nums">
                <NoteCount count={withTags(notes, view.tags).length} />
              </span>
            </>,
          ),
        )}
      </div>
    </div>
  );
}

const viewLook =
  "h-11 flex-none cursor-pointer border-b-2 border-transparent text-base font-medium whitespace-nowrap text-muted -outline-offset-2! hover:text-text aria-[current=true]:border-text aria-[current=true]:text-text pointer-fine:h-8 pointer-fine:text-sm";

/** What the dialog asks a name for: a new view of the tags, or with an id one that is there. */
type Asked = Omit<SavedView, "id"> & { attempt: number; id?: string };

/**
 * A way to save the chosen tags as a view or, in a view, what can be done to it. The children, and the button for a new
 * note, are right of the way to save, so that they stay in place as it comes and goes.
 */
export function ViewActions({ children }: { children: React.ReactNode }) {
  const { chosen } = useFilter();
  const { current } = useViews();
  const revalidator = useRevalidator();
  const menuId = useId();
  const menu = useRef<HTMLDivElement>(null);
  const menuButton = useRef<HTMLButtonElement>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  const [asked, setAsked] = useState<Asked>();
  // Tells one dialog, and one notice, from the next.
  const attempt = useRef(0);
  const [notice, setNotice] = useState<Notice>();
  const list = useListAddress();

  // A step back has changed the list under the dialog.
  useEffect(() => dialog.current?.close(), [list]);

  // The dialog opens in the same press, or iOS shows no keyboard for the field. It gives the focus back to what has it
  // now, which is the button only if told so: Safari does not focus one by a press.
  const ask = (button: HTMLElement, about: Omit<Asked, "attempt">) => {
    moveFocus(button);
    flushSync(() => setAsked({ ...about, attempt: ++attempt.current }));
    dialog.current!.showModal();
  };

  const notify = (message: string, more: Partial<Notice>) => setNotice({ attempt: ++attempt.current, message, ...more });

  /** The buttons change with the views, so the focus goes to the heading. */
  const settle = async () => {
    await revalidator.revalidate();
    focusHeading();
  };

  const undo = async (view: SavedView) => {
    try {
      await updateView(view);
      setNotice(undefined);
      await settle();
    } catch (failure) {
      notify(sayWhy(failure, "The view is still deleted."), { failed: true });
    }
  };

  const remove = async (view: SavedView) => {
    try {
      await deleteView(view.id);
      await settle();
      notify("View deleted", { action: { label: "Undo", run: () => undo(view) } });
    } catch (failure) {
      notify(sayWhy(failure, "Nothing was deleted."), { failed: true });
    }
  };

  return (
    <>
      {chosen.length > 0 && !current && !chosen.includes(untagged) && (
        <Button variant="ghost" onClick={(event) => ask(event.currentTarget, { tags: chosen, name: chosen.length === 1 ? chosen[0] : "" })}>
          Save view
        </Button>
      )}
      {children}
      <NewNoteLink tags={chosen} />
      {current && (
        <>
          <IconButton ref={menuButton} label="View actions" popoverTarget={menuId} className={headerIconClass}>
            <Icon d={ellipsis} className="size-4 stroke-[2.5]" />
          </IconButton>
          <Menu ref={menu} id={menuId} label="View actions">
            <button
              type="button"
              className={`${buttonClass("ghost")} w-full justify-start`}
              onClick={() => {
                // Hidden first: the menu, as it hides, would take the focus out of the dialog.
                menu.current!.hidePopover();
                ask(menuButton.current!, current);
              }}
            >
              Rename view
            </button>
            <button
              type="button"
              popoverTarget={menuId}
              popoverTargetAction="hide"
              className={`${buttonClass("ghost")} w-full justify-start`}
              onClick={() => remove(current)}
            >
              Delete view
            </button>
          </Menu>
        </>
      )}
      <dialog
        ref={dialog}
        aria-label={asked?.id ? "Rename view" : "Save view"}
        className={dialogClass}
      >
        {asked && <NameForm key={asked.attempt} asked={asked} />}
      </dialog>
      <Toast notice={notice} onClose={() => setNotice(undefined)} returnFocus={focusHeading} />
    </>
  );
}

function NameForm({ asked: { id, tags, name: first } }: { asked: Asked }) {
  const { notes, views } = useRoot();
  const revalidator = useRevalidator();
  const errorId = useId();
  const input = useRef<HTMLInputElement>(null);
  const [name, setName] = useState(first);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const clean = name.trim();
  // Also for views that come while the dialog is open.
  const taken = !busy && views.some((other) => other.id !== id && other.name.toLowerCase() === clean.toLowerCase());
  const error = taken ? "There is a view with this name." : failure;

  // `showModal()` focuses the element with the attribute. React's `autoFocus` sets none. Typing replaces the name.
  useLayoutEffect(() => {
    input.current!.setAttribute("autofocus", "");
    input.current!.select();
  }, []);

  const save = async (event: React.FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setFailure(undefined);

    try {
      await (id ? updateView({ id, name: clean, tags }) : createView({ name: clean, tags }));
      await revalidator.revalidate();
      // The form is gone if the person has cancelled and opened the dialog anew, which then stays.
      input.current?.closest("dialog")!.close();
      focusHeading();
    } catch (failure) {
      setFailure(sayWhy(failure, "The view was not saved."));
      setBusy(false);
    }
  };

  return (
    <form onSubmit={save}>
      <h1 className="text-lg font-semibold">{id ? "Rename view" : "Save view"}</h1>
      {!id && <p className="mt-2 text-sm">A view shows all notes with these tags, new ones too.</p>}
      <p className="mt-2 text-sm wrap-anywhere text-muted">
        {tags.map((tag) => `#${tag}`).join(" ")} · {countNotes(withTags(notes, tags).length)}
      </p>
      <input
        ref={input}
        type="text"
        aria-label="Name"
        aria-invalid={!!error}
        aria-describedby={errorId}
        placeholder="Name"
        autoComplete="off"
        maxLength={100}
        value={name}
        onChange={(event) => {
          setName(event.target.value);
          setFailure(undefined);
        }}
        className="mt-3 h-11 w-full rounded-md border border-border bg-bg px-3 text-base placeholder:text-faint pointer-fine:h-9 pointer-fine:text-sm"
      />
      <p id={errorId} role="alert" className="mt-2 min-h-5 text-sm text-accent">
        {error}
      </p>
      <div className="mt-3 flex justify-end gap-2">
        <Button variant="secondary" onClick={(event) => event.currentTarget.closest("dialog")!.close()}>
          Cancel
        </Button>
        <Button variant="primary" type="submit" disabled={busy || clean === "" || taken}>
          Save
        </Button>
      </div>
    </form>
  );
}
