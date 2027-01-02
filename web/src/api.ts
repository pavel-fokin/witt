import { accountHeader, isOfAnother } from "./account";

export type NoteSummary = {
  id: string;
  title: string;
  tags: string[];
  revision: number;
  hash: string;
  updatedAt: string;
  /** In the lists: somebody else made or changed it, and the person has not read that on any device. */
  unread?: boolean;
  /** The person whose note it is, if that is another one, who shares it. */
  sharedBy?: string;
  /** The other people who have it. */
  sharedWith?: string[];
};

export type Note = NoteSummary & { content: string };

/** A note in the trash. */
export type DeletedNote = NoteSummary & { deletedAt: string };

/** Who did something. `id` is the name of an agent, if it is known, and of another person. The one whose page this is has none. */
export type Actor = { type: "user" | "agent" | "witt" | "unknown"; id?: string };

/** Who did something in a note. `person` is the one whose agent it was, if that is another person. */
export type By = { actor: Actor; person?: string };

export type RevisionSummary = By & {
  number: number;
  reason: string;
  /** "" for revisions made before the field existed. */
  source: "web" | "cli" | "api" | "";
  createdAt: string;
  /** Of the content, in characters. */
  length: number;
};

export type Revision = RevisionSummary & { title: string; tags: string[]; content: string };

/** The server finds the tags in the content. */
export type NoteInput = { content: string; reason?: string };

/** A rejected request, with the status the server answered. */
export class HttpError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

/** What to tell of a request that failed: `so` is what that means for the person. */
export const sayWhy = (failure: unknown, so: string) => (failure instanceof HttpError ? failure.message : `Cannot reach the server. ${so}`);

/** The server did not answer, or failed: another try may work, and a note already on screen is still good. */
export function isUnavailable(error: unknown): boolean {
  return error instanceof TypeError || (error instanceof HttpError && error.status >= 500);
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const sent = body === undefined ? undefined : JSON.stringify(body);
  const response = await fetch(`/api${path}`, {
    method,
    headers: { ...accountHeader(), ...(sent !== undefined && { "Content-Type": "application/json" }) },
    body: sent,
    signal,
    // A save goes through even if the tab closes meanwhile. Browsers allow that only up to 64 KB.
    keepalive: sent !== undefined && new Blob([sent]).size < 64_000,
  });
  // What this page shows is of the one before. A change fails, so that what was written is kept as a draft first.
  if (method === "GET" && isOfAnother(response)) {
    location.reload();
    await new Promise(() => {});
  }
  const json = await response.json().catch(() => null);
  if (!response.ok) throw new HttpError(json?.error ?? response.statusText, response.status);

  return json as T;
}

const get = <T>(path: string, signal?: AbortSignal) => request<T>("GET", path, undefined, signal);

/** With `sharing` the person can change here who has a note. Elsewhere, as in the Mac app, only what a sync has brought is shown. */
export const getUser = (signal?: AbortSignal) => get<{ id: string; username: string; signOut: boolean; sharing: boolean }>("/user", signal);

/** A note in the list. One found by a query tells what was found: a piece of its text, and the words as the note has them. */
export type FoundNote = NoteSummary & { excerpt?: string; matched?: string[] };

/** `tags` are joined by commas; a note must have them all. */
export function getNotes(filter: { q?: string; tags?: string }, signal?: AbortSignal) {
  const params = new URLSearchParams();
  if (filter.q) params.set("q", filter.q);
  if (filter.tags) params.set("tags", filter.tags);

  return get<FoundNote[]>(`/notes?${params}`, signal);
}

const pathOf = (id: string) => `/notes/${encodeURIComponent(id)}`;

export const getNote = (id: string, signal?: AbortSignal) => get<Note>(pathOf(id), signal);

export const getRevisions = (id: string, signal?: AbortSignal) =>
  get<RevisionSummary[]>(`${pathOf(id)}/revisions`, signal);

export const getRevision = (id: string, number: string, signal?: AbortSignal) =>
  get<Revision>(`${pathOf(id)}/revisions/${encodeURIComponent(number)}`, signal);

/** How often one author has read a note. */
export type ReadCount = By & {
  count: number;
  lastAt: string;
};

/** The person first, then other people, then the others, each time the one who read most first. */
export const getReads = (id: string, signal?: AbortSignal) => get<ReadCount[]>(`${pathOf(id)}/reads`, signal);

/** Says that the person has read a revision of a note. */
export const recordRead = (id: string, revision: number) => request<null>("POST", `${pathOf(id)}/reads`, { revision });

/** A named choice of tags. It shows the notes that have them all. */
export type SavedView = { id: string; name: string; tags: string[] };

/** In the order in which they were first saved. */
export const getViews = (signal?: AbortSignal) => get<SavedView[]>("/views", signal);

export const createView = (view: Omit<SavedView, "id">) => request<SavedView>("POST", "/views", view);

/** Gives the view this name and these tags. A deleted one is back, in the place it had. */
export const updateView = ({ id, name, tags }: SavedView) => request<SavedView>("PUT", `/views/${id}`, { name, tags });

export const deleteView = (id: string) => request<null>("DELETE", `/views/${id}`);

export const createNote = (input: NoteInput) => request<Note>("POST", "/notes", input);

/** Makes the `id` of an edit: a UUID that starts with the time, as the server makes them. */
export function newEditId(): string {
  const time = Date.now().toString(16).padStart(12, "0");
  const random = Array.from(crypto.getRandomValues(new Uint8Array(9)), (byte) => byte.toString(16).padStart(2, "0")).join("");
  return `${time.slice(0, 8)}-${time.slice(8)}-7${random.slice(0, 3)}-8${random.slice(3, 6)}-${random.slice(6)}`;
}

/** An edit of a note. One sent again with the same `id` changes nothing if the server has it, and the answer is the note as it is. */
type Edit = NoteInput & { id?: string };

/**
 * `revision` and `hash` are those of the note the edit started from; the server answers 409 if the note has moved on. The
 * number alone does not tell: a sync that resolves a conflict can put another text under it.
 */
export const updateNote = (id: string, input: Edit & { revision: number; hash?: string }) =>
  request<Note>("PUT", pathOf(id), input);

/**
 * Saves an edit that started from the text `base` and keeps what was changed in the note since. If both changed the same
 * line, that of the edit stays with `overwrite`, and without it the server answers 409. The answer can have more than `content`.
 */
export const mergeNote = (id: string, input: Edit & { base: string; overwrite: boolean }) => request<Note>("PUT", pathOf(id), input);

export const deleteNote = (id: string) => request<null>("DELETE", pathOf(id));

/** The notes deleted in the last 30 days, the most recently deleted first. */
export const getTrash = (signal?: AbortSignal) => get<DeletedNote[]>("/trash", signal);

export const restoreNote = (id: string) => request<Note>("POST", `/trash/${encodeURIComponent(id)}/restore`);

/** An invitation to a note, as its owner has it. One without a username is a link. */
export type Invitation = { id: string; username?: string; expiresAt?: string };

/** Who has a note: `owner` if it is another person, and the others. Only the owner gets the invitations. */
export type WhoHas = { owner?: string; members: { id: string; username: string }[]; invitations: Invitation[] };

export const getWhoHas = (id: string, signal?: AbortSignal) => get<WhoHas>(`${pathOf(id)}/sharing`, signal);

export const invite = (id: string, username: string) => request<Invitation>("POST", `${pathOf(id)}/invitations`, { username });

/** Makes a link that one person can use. Only this answer has it. */
export const inviteByLink = (id: string) => request<Invitation & { link: string }>("POST", `${pathOf(id)}/invitations`, {});

export const uninvite = (id: string, invitation: string) => request<null>("DELETE", `${pathOf(id)}/invitations/${invitation}`);

export const removeMember = (id: string, member: string) => request<null>("DELETE", `${pathOf(id)}/members/${member}`);

/** Takes the note from everyone else, and the invitations back. */
export const stopSharing = (id: string) => request<null>("DELETE", `${pathOf(id)}/members`);

/** Gives up a note of another person. With `copy` the answer is a new note of one's own with its text. */
export const leaveNote = (id: string, copy: boolean) => request<Note | null>("POST", `${pathOf(id)}/leave`, { copy });

/** An invitation as the one whom it is for has it. */
export type Waiting = { id: string; from: string; title: string };

/** None where sharing is not changed. */
export const getInvitations = (signal?: AbortSignal) => get<Waiting[]>("/invitations", signal);

export const acceptInvitation = (id: string) => request<Note>("POST", `/invitations/${id}/accept`);

export const declineInvitation = (id: string) => request<null>("DELETE", `/invitations/${id}`);

/** What a program sends to act on the notes of the person. `name` is the author of what it does, and `hint` how the token ends. */
export type Token = {
  id: string;
  name: string;
  hint: string;
  createdAt: string;
  /** Not there if nobody has used it. */
  usedAt?: string;
  /** Only there for an app that the person has connected, which has no token to copy. */
  expiresAt?: string;
  /** It is of a computer, which keeps its own copy of the notes. */
  sync?: boolean;
};

/** Whether it is of an app that the person has connected, and not one that they have made. */
export const isConnection = (token: Token) => !!token.expiresAt;

/** The newest first. `server` tells of one more, which the environment of the server gives. */
export const getTokens = (signal?: AbortSignal) => get<{ tokens: Token[]; server: boolean }>("/tokens", signal);

/** A token just made. Only this answer has the `token` itself. */
export type NewToken = Token & { token: string };

export const createToken = (name: string, sync: boolean) => request<NewToken>("POST", "/tokens", { name, sync });

export const revokeToken = (id: string) => request<null>("DELETE", `/tokens/${id}`);
