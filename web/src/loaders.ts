import { useRouteLoaderData, type LoaderFunctionArgs, type ShouldRevalidateFunction } from "react-router";
import { getNote, getNotes, getRevision, getRevisions, getUser, HttpError, isUnavailable } from "./api";

export const rootId = "root";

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

const loadPage = <T>(loader: string, request: Request, fetch: () => Promise<T>) => load(loader, new URL(request.url).pathname, fetch);

export function loadRoot({ request }: LoaderFunctionArgs) {
  // The same path for every address: once loaded, the layout never fails because of the server, and an open editor keeps its text.
  return load("root", "", async () => {
    const [user, notes] = await Promise.all([getUser(request.signal), getNotes({ q: "", tags: "" }, request.signal)]);

    return { username: user.username, notes };
  });
}

/** A note's list changes with every save, so the root reloads on every move. */
export const alwaysRevalidate: ShouldRevalidateFunction = () => true;

export function useRoot() {
  return useRouteLoaderData<Awaited<ReturnType<typeof loadRoot>>>(rootId)!;
}

export const loadNote = ({ request, params }: LoaderFunctionArgs) => loadPage("note", request, () => getNote(params.id!, request.signal));

export const loadHistory = ({ request, params }: LoaderFunctionArgs) =>
  loadPage("history", request, async () => {
    const [note, revisions] = await Promise.all([getNote(params.id!, request.signal), getRevisions(params.id!, request.signal)]);

    return { note, revisions };
  });

export const loadRevision = ({ request, params }: LoaderFunctionArgs) =>
  loadPage("revision", request, () => getRevision(params.id!, params.revision!, request.signal));

/**
 * The editor reads its note once, when it opens. A poll must not hand it a newer revision,
 * or the conflict check would pass over what the agent wrote.
 */
export const loadOnce: ShouldRevalidateFunction = ({ currentParams, nextParams }) => currentParams.id !== nextParams.id;

export const isNotFound = (error: unknown) => error instanceof HttpError && error.status === 404;
