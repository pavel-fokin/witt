/** Says in the Mac app that the last sync failed. The app marks the page, so no loader knows of it. */
export const SyncStatus = ({ className }: { className: string }) => <p className={`hidden flex-none py-2 text-sm text-faint unsynced:block ${className}`}>Not synced</p>;
