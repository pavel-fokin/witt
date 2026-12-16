export type NoteSummary = {
  id: string;
  slug: string;
  title: string;
  tags: string[];
  revision: number;
  updatedAt: string;
};

export type Note = NoteSummary & { content: string };

export type RevisionSummary = {
  number: number;
  reason: string;
  /** "" for revisions made before the field existed. */
  source: "web" | "cli" | "";
  createdAt: string;
};

export type Revision = RevisionSummary & { slug: string; title: string; tags: string[]; content: string };

export type NoteInput = { content: string; tags: string[]; reason: string };

/** A rejected request, with the status the server answered. */
export class HttpError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

/** The server did not answer, or failed: another try may work, and a note already on screen is still good. */
export function isUnavailable(error: unknown): boolean {
  return error instanceof TypeError || (error instanceof HttpError && error.status >= 500);
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const response = await fetch(`/api${path}`, {
    method,
    headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal,
  });
  const json = await response.json().catch(() => null);
  if (!response.ok) throw new HttpError(json?.error ?? response.statusText, response.status);

  return json as T;
}

export const getUser = (signal?: AbortSignal) => request<{ username: string }>("GET", "/user", undefined, signal);

export function getNotes(filter: { q: string; tags: string[] }, signal?: AbortSignal) {
  const params = new URLSearchParams();
  if (filter.q) params.set("q", filter.q);
  if (filter.tags.length > 0) params.set("tags", filter.tags.join(","));

  return request<NoteSummary[]>("GET", `/notes?${params}`, undefined, signal);
}

export const getNote = (id: string, signal?: AbortSignal) => request<Note>("GET", `/notes/${encodeURIComponent(id)}`, undefined, signal);

export const getRevisions = (id: string, signal?: AbortSignal) =>
  request<RevisionSummary[]>("GET", `/notes/${encodeURIComponent(id)}/revisions`, undefined, signal);

export const getRevision = (id: string, number: string, signal?: AbortSignal) =>
  request<Revision>("GET", `/notes/${encodeURIComponent(id)}/revisions/${encodeURIComponent(number)}`, undefined, signal);

export const createNote = (input: NoteInput) => request<Note>("POST", "/notes", input);

/** `revision` is the revision the edit started from; the server answers 409 if the note has moved on. */
export const updateNote = (id: string, input: NoteInput & { revision: number }) =>
  request<Note>("PUT", `/notes/${encodeURIComponent(id)}`, input);
