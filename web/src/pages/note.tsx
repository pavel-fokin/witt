import { Link, useLoaderData } from "react-router";
import type { loadNote } from "../loaders";
import { Markdown } from "../components/markdown";
import { NoteMeta } from "../components/note-meta";
import { column, PageHeader } from "../components/page-header";
import { SearchButton } from "../components/search";
import { buttonClass } from "../components/ui/button";

export function Note() {
  const note = useLoaderData<Awaited<ReturnType<typeof loadNote>>>();
  const path = `/notes/${note.id}`;

  return (
    <>
      <PageHeader
        title={note.title}
        actions={
          <>
            <SearchButton />
            <Link to={`${path}/history`} className={buttonClass("ghost")}>
              History
            </Link>
            <Link to={`${path}/edit`} className={buttonClass("primary")}>
              Edit
            </Link>
          </>
        }
      />
      <article className={column}>
        <NoteMeta id={note.id} tags={note.tags} time={note.updatedAt} />
        <Markdown text={note.content} />
      </article>
    </>
  );
}
