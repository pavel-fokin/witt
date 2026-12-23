/** Says in the Mac app that the last sync failed. The app marks the page, so no loader knows of it. */
export const SyncStatus = () => <p className="hidden flex-none px-5 py-2 text-sm text-faint unsynced:block">Not synced</p>;
