/** A small dialog in the middle of the page, with a question or a field. */
export const dialogClass = "m-auto w-[min(24rem,calc(100%-2rem))] rounded-xl border border-border bg-panel p-5 text-text";

/** Its field. */
export const dialogFieldClass = "h-11 w-full rounded-md border border-border bg-bg px-3 text-base placeholder:text-faint pointer-fine:h-9 pointer-fine:text-sm";

/** Closes the dialog that the pressed button is in. */
export const closeDialog = (event: React.MouseEvent) => event.currentTarget.closest("dialog")!.close();

/** A dialog with a field and what it finds: a card from md up, and a sheet from the bottom of a phone. */
export const searchPanelClass =
  "search-panel mx-0 mt-auto mb-0 h-[calc(100dvh-3.5rem-var(--sheet-top,0px))] max-h-none w-full max-w-none flex-col overflow-hidden rounded-t-2xl bg-panel text-text open:flex md:mx-auto md:mt-30 md:h-fit md:max-h-[calc(100dvh-10rem)] md:w-150 md:rounded-xl md:border md:border-border";

/** What the dialog finds. The end of it can be scrolled over the keyboard of a phone. */
export const searchListClass = "scroll-list min-h-0 overflow-y-auto p-2 pb-[calc(var(--covered,0px)+0.5rem)] outline-none";

/** Opens the dialog with the focus on its field or, without one, on its list, which must have a `tabIndex`. */
export function showSearchPanel(dialog: HTMLDialogElement, list: HTMLElement, field: HTMLElement | null) {
  // `showModal()` focuses the element with the attribute. React's `autoFocus` sets none.
  list.setAttribute("autofocus", "");
  dialog.showModal();
  // The sheet is still below the screen of a phone, and iOS would move the page up to show the field there.
  field?.focus({ preventScroll: true });
}
