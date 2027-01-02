/** What this browser keeps of each account apart from the others: several people can sign in to witt here, one after the other. */

let account: string | undefined;

/** The key in the storage of the browser for what only this account is to see. A username can change, so it goes by the id. */
export const ownKey = (key: string) => `${account}/${key}`;

const header = "Witt-Account";

/** Goes with each request, for the server to refuse it if somebody else has signed in meanwhile in another tab. */
export const accountHeader = (): Record<string, string> => (account === undefined ? {} : { [header]: account });

/** Whether the server has refused a request for that. */
export const isOfAnother = (response: Response) => response.headers.has(header);

/**
 * Says whose page this is. False if it was somebody else's until now, who has signed in in another tab: then the page is
 * loaded anew, and an edit that is open in it stays among the drafts of the one who wrote it.
 */
export function startAccount(id: string): boolean {
  if (account === undefined) {
    account = id;
    adopt();
  }
  if (account === id) return true;

  location.reload();
  return false;
}

/** What was kept before accounts were told apart goes to the first one that opens the page, who is almost always the only one. */
function adopt() {
  try {
    for (const key of Object.keys(localStorage)) {
      if (key !== "seen" && key !== "reviewed" && !key.startsWith("draft:")) continue;

      // A tab from before the update can write its draft again after that: both stay.
      if (localStorage.getItem(ownKey(key)) !== null) continue;

      localStorage.setItem(ownKey(key), localStorage.getItem(key)!);
      localStorage.removeItem(key);
    }
  } catch {
    // Blocked or full: what could not be moved stays for the next time.
  }
}
