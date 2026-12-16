import { useRouteLoaderData, type LoaderFunctionArgs, type ShouldRevalidateFunction } from "react-router";
import { getNote, getNotes, getRevision, getRevisions, getUser, HttpError, isUnavailable } from "./api";

export const rootId = "root";

const lastGood = new Map<string, unknown>();

/**
 * Every poll runs the loaders again. A poll that fails because the server is gone keeps the page the person reads,
 * so `load` answers with the last good result for the same address. A page never loaded has none, and fails.
 */
async function load<T>(loader: string, request: Request, fetch: () => Promise<T>): Promise<T> {
  // Every loader of a page gets the page's address, so the loader's name is part of the key.
  const key = `${loader} ${request.url}`;

  try {
    const value = await fetch();
    lastGood.set(key, value);
    return value;
  } catch (error) {
    if (isUnavailable(error) && lastGood.has(key)) return lastGood.get(key) as T;
    throw error;
  }
}

/** The search text and tags the address carries; the list in the sidebar follows them. */
export function readFilter(params: URLSearchParams) {
  return { q: params.get("q") ?? "", tags: (params.get("tags") ?? "").split(",").filter(Boolean) };
}

export function loadRoot({ request }: LoaderFunctionArgs) {
  return load("root", request, async () => {
    const filter = readFilter(new URL(request.url).searchParams);
    const filtered = filter.q !== "" || filter.tags.length > 0;
    // The unfiltered list gives the tags and the latest note, so they stay while the search narrows the list.
    const [user, all, shown] = await Promise.all([
      getUser(request.signal),
      getNotes({ q: "", tags: [] }, request.signal),
      filtered ? getNotes(filter, request.signal) : undefined,
    ]);

    return { username: user.username, all, shown: shown ?? all };
  });
}

/** A note's list changes with every save, so the root reloads on every move. */
export const alwaysRevalidate: ShouldRevalidateFunction = () => true;

export function useRoot() {
  return useRouteLoaderData<Awaited<ReturnType<typeof loadRoot>>>(rootId)!;
}

export const loadNote = ({ request, params }: LoaderFunctionArgs) => load("note", request, () => getNote(params.id!, request.signal));

export const loadHistory = ({ request, params }: LoaderFunctionArgs) =>
  load("history", request, async () => {
    const [note, revisions] = await Promise.all([getNote(params.id!, request.signal), getRevisions(params.id!, request.signal)]);

    return { note, revisions };
  });

export const loadRevision = ({ request, params }: LoaderFunctionArgs) =>
  load("revision", request, () => getRevision(params.id!, params.revision!, request.signal));

/** Typing in the search changes only the address's query, and the page shown stays as it is. */
export const keepOnSearch: ShouldRevalidateFunction = ({ currentUrl, nextUrl, defaultShouldRevalidate }) =>
  currentUrl.pathname === nextUrl.pathname && currentUrl.search !== nextUrl.search ? false : defaultShouldRevalidate;

/**
 * The editor reads its note once, when it opens. A poll must not hand it a newer revision,
 * or the conflict check would pass over what the agent wrote.
 */
export const loadOnce: ShouldRevalidateFunction = ({ currentParams, nextParams }) => currentParams.id !== nextParams.id;

export const isNotFound = (error: unknown) => error instanceof HttpError && error.status === 404;
