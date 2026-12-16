import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, RouterProvider } from "react-router";
import App, { RootError } from "./app";
import { alwaysRevalidate, keepOnSearch, loadHistory, loadNote, loadOnce, loadRevision, loadRoot, rootId } from "./loaders";
import { EditNote, NewNote } from "./pages/editor";
import { History } from "./pages/history";
import { Home } from "./pages/home";
import { Note } from "./pages/note";
import { NotFound } from "./pages/not-found";
import { PageError } from "./pages/page-error";
import { Revision } from "./pages/revision";
import "./index.css";

const router = createBrowserRouter([
  {
    id: rootId,
    Component: App,
    ErrorBoundary: RootError,
    loader: loadRoot,
    shouldRevalidate: alwaysRevalidate,
    HydrateFallback: () => null,
    children: [
      {
        // A page that fails shows its error inside the layout.
        ErrorBoundary: PageError,
        children: [
          { index: true, Component: Home },
          { path: "new", Component: NewNote },
          { path: "notes/:id", Component: Note, loader: loadNote, shouldRevalidate: keepOnSearch },
          { path: "notes/:id/edit", Component: EditNote, loader: loadNote, shouldRevalidate: loadOnce },
          { path: "notes/:id/history", Component: History, loader: loadHistory, shouldRevalidate: keepOnSearch },
          { path: "notes/:id/history/:revision", Component: Revision, loader: loadRevision, shouldRevalidate: keepOnSearch },
          { path: "*", Component: NotFound },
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
