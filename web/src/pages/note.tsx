import { Link, useLoaderData, useLocation } from "react-router";
import type { loadNote } from "../loaders";
import { Markdown } from "../components/markdown";
import { NoteMeta } from "../components/note-meta";
import { column, PageHeader } from "../components/page-header";
import { buttonClass } from "../components/ui/button";

export function Note() {
  const note = useLoaderData<Awaited<ReturnType<typeof loadNote>>>();
  const { search } = useLocation();
  const path = `/notes/${note.id}`;

  return (
    <>
      <PageHeader
        title={note.title}
        actions={
          <>
            <Link to={{ pathname: `${path}/history`, search }} className={buttonClass("ghost")}>
              History
            </Link>
            <Link to={{ pathname: `${path}/edit`, search }} className={buttonClass("primary")}>
              Edit
            </Link>
          </>
        }
      />
      <article className={column}>
        <NoteMeta id={note.id} slug={note.slug} tags={note.tags} time={note.updatedAt} />
        <Markdown text={note.content} />
      </article>
    </>
  );
}
