import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, Navigate } from "react-router";
import { RouterProvider } from "react-router/dom";
import App, { RootError } from "./app";
import { NotesLayout } from "./components/layout";
import { historyId, loadHistory, loadNote, loadRevision, loadRoot, loadTokens, revalidateRoot, rootId } from "./loaders";
import { Access } from "./pages/access";
import { Archive } from "./pages/archive";
import { History, HistoryLayout } from "./pages/history";
import { Home } from "./pages/home";
import { NewNote } from "./pages/new-note";
import { Note } from "./pages/note";
import { NotFound } from "./pages/not-found";
import { PageError } from "./pages/page-error";
import { Revision } from "./pages/revision";
import { Trash } from "./pages/trash";
import "./index.css";

const router = createBrowserRouter([
  {
    id: rootId,
    Component: App,
    ErrorBoundary: RootError,
    loader: loadRoot,
    shouldRevalidate: revalidateRoot,
    HydrateFallback: () => null,
    // A page that fails shows its error inside its layout.
    children: [
      {
        Component: NotesLayout,
        children: [
          {
            ErrorBoundary: PageError,
            children: [
              { index: true, Component: Home },
              { path: "new", Component: NewNote },
              { path: "notes/:id", Component: Note, loader: loadNote },
              {
                id: historyId,
                path: "notes/:id/revisions",
                Component: HistoryLayout,
                loader: loadHistory,
                children: [
                  {
                    ErrorBoundary: PageError,
                    children: [
                      { index: true, Component: History },
                      { path: ":revision", Component: Revision, loader: loadRevision },
                    ],
                  },
                ],
              },
              { path: "archive", Component: Archive },
              { path: "trash", Component: Trash },
              { path: "settings", element: <Navigate to="/settings/access" replace /> },
              { path: "settings/access", Component: Access, loader: loadTokens },
              { path: "*", Component: NotFound },
            ],
          },
        ],
      },
    ],
  },
]);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
