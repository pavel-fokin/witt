import { startAccount } from "./account";
import { useRouteLoaderData, type LoaderFunctionArgs, type ShouldRevalidateFunction } from "react-router";
import { getInvitations, getNote, getNotes, getRevision, getTokens, getTrash, getRevisions, getUser, getViews, HttpError, isUnavailable, type Note } from "./api";

export const rootId = "root";
export const historyId = "history";

const lastGood = new Map<string, { path: string; value: unknown }>();

/**
 * Every poll runs the loaders again. A poll that fails because the server is gone keeps the page the person reads,
 * so `load` answers with the last good result of the loader, if it is for the same path. Otherwise it fails.
 */
async function load<T>(loader: string, path: string, fetch: () => Promise<T>): Promise<T> {
  try {
    const value = await fetch();
    lastGood.set(loader, { path, value });
    return value;
  } catch (error) {
    const last = lastGood.get(loader);
    if (isUnavailable(error) && last?.path === path) return last.value as T;
    throw error;
  }
}

/** If the server goes away right after a save, a poll falls back to the saved note, not to the one before it. */
export const keepLoaded = (note: Note) => lastGood.set("note", { path: `/notes/${note.id}`, value: note });

const loadPage = <T>(loader: string, request: Request, fetch: () => Promise<T>) => load(loader, new URL(request.url).pathname, fetch);

export function loadRoot({ request }: LoaderFunctionArgs) {
  // The same path for every address: once loaded, the layout never fails because of the server, and an open editor keeps its text.
  return load("root", "", async () => {
    const [user, invitations, notes, deleted, views] = await Promise.all([
      getUser(request.signal),
      getInvitations(request.signal),
      getNotes({}, request.signal),
      getTrash(request.signal),
      getViews(request.signal),
    ]);
    // Nothing of another account is shown on this page while it is loaded anew.
    if (!startAccount(user.id)) await new Promise(() => {});

    return { ...user, invitations, notes, deleted, views };
  });
}

/** The list changes with every save, so the root reloads on every move, but for one from list to list, which so takes no time. Polls go on. */
export const revalidateRoot: ShouldRevalidateFunction = ({ currentUrl, nextUrl, defaultShouldRevalidate }) =>
  currentUrl.pathname !== "/" || nextUrl.pathname !== "/" || (currentUrl.search === nextUrl.search && defaultShouldRevalidate);

export function useRoot() {
  return useRouteLoaderData<Awaited<ReturnType<typeof loadRoot>>>(rootId)!;
}

export const loadNote = ({ request, params }: LoaderFunctionArgs) => loadPage("note", request, () => getNote(params.id!, request.signal));

export const loadTokens = ({ request }: LoaderFunctionArgs) => loadPage("tokens", request, () => getTokens(request.signal));

export const loadHistory = ({ request, params }: LoaderFunctionArgs) =>
  loadPage("history", request, async () => {
    const [note, revisions] = await Promise.all([getNote(params.id!, request.signal), getRevisions(params.id!, request.signal)]);

    return { note, revisions };
  });

export const useHistory = () => useRouteLoaderData<Awaited<ReturnType<typeof loadHistory>>>(historyId)!;

export const loadRevision = ({ request, params }: LoaderFunctionArgs) =>
  loadPage("revision", request, async () => {
    const get = (number: string) => getRevision(params.id!, number, request.signal);
    const number = Number(params.revision);
    const [revision, previous] = await Promise.all([get(params.revision!), number > 1 ? get(String(number - 1)) : undefined]);

    return { revision, previous };
  });

/** The note was of another person, who has taken it back. */
export const isNoLongerShared = (error: unknown) => isNotFound(error) && (error as HttpError).message.endsWith("no longer shared with you");

export const isNotFound = (error: unknown) => error instanceof HttpError && error.status === 404;
