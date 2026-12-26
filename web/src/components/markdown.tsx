import { memo, useLayoutEffect, useRef } from "react";
import ReactMarkdown, { defaultUrlTransform, type Components } from "react-markdown";
import { Link, useNavigate, useParams, type LinkProps } from "react-router";
import rehypeKatex from "rehype-katex";
import remarkGfm from "remark-gfm";
import remarkMath from "remark-math";
import "katex/dist/katex.min.css";
import { remarkChanges } from "../changes";
import { useCameFrom, type Handover, type LinkState } from "../hooks/use-handover";
import type { Node, Place } from "../agent-changes";
import { pageOf } from "../note-links";
import { remarkReview } from "../review";
import { colorTags, nameIn, rehypeTags, tagElement } from "../tags";
import { rehypeTasks } from "../tasks";

/** A link to another note. It marks the page it opens with the note it stands in, for the way back. */
function NoteLink({ to, ...props }: LinkProps) {
  const { id } = useParams();
  const cameFrom = useCameFrom();
  // A link to the note itself keeps the mark there is, and makes none.
  const state: LinkState = to === `/notes/${id}` ? cameFrom : { from: id };

  return <Link to={to} state={state} {...props} />;
}

/**
 * A tag that leads to the list of its notes. It is no `a`, as the choice of tags has no address: there is nothing to open in a new tab,
 * or to come along when the text is copied.
 */
function TagLink({ children }: { children: string }) {
  const navigate = useNavigate();
  const go = () => navigate("/", { state: { choose: [nameIn(children)] } satisfies Handover });

  return (
    <span
      role="link"
      tabIndex={0}
      className="tag-link"
      // Selecting its letters is not a press on it.
      onClick={() => getSelection()?.isCollapsed !== false && go()}
      onKeyDown={(event) => event.key === "Enter" && go()}
    >
      {children}
    </span>
  );
}

const components: Components & Record<typeof tagElement, typeof TagLink> = {
  [tagElement]: TagLink,

  a: ({ node: _, href, ...props }) => {
    const page = pageOf(href);
    // The editor takes the address from data-href when the link is pasted there.
    if (page) return <NoteLink to={page} data-href={href} {...props} />;

    // Other sites open in a new tab, so reading the note is not lost.
    const external = /^https?:\/\//i.test(href ?? "");

    return <a href={href} {...(external && { target: "_blank", rel: "noreferrer" })} {...props} />;
  },
  // The table scrolls inside its own box, so a wide one never widens the page.
  table: ({ node: _, ...props }) => (
    <div className="mb-4 overflow-x-auto">
      <table {...props} />
    </div>
  ),
};

/** How the text is written, the same in every view. */
const syntax = [remarkGfm, remarkMath];

let processor: { parse(text: string): unknown };
// Takes the parser that renders the notes: the changes of a note are counted before it is shown with them.
ReactMarkdown({
  remarkPlugins: [
    ...syntax,
    function (this: typeof processor) {
      processor = this;
    },
  ],
});

/** The markdown tree of a text, as it is rendered. */
export const parse = (text: string) => processor.parse(text) as Node;

/** Only the links that are safe, and those to notes. */
const urlTransform = (url: string) => (pageOf(url) ? url : defaultUrlTransform(url));

/**
 * Renders GitHub-flavoured markdown, with formulas between $ or $$; raw HTML in the text stays text. With `previous`, shows what changed since that text.
 * With `places`, shows old and new together where agents changed the text. With `tickable` its to-dos can be ticked: the box that
 * a change event comes from has in `data-at` where the words of its to-do are in the text. With `tagLinks` a press on a tag opens the list of its notes.
 */
export const Markdown = memo(function Markdown({ text, previous, places, tickable, tagLinks }: { text: string; previous?: string; places?: Place[]; tickable?: boolean; tagLinks?: boolean }) {
  const root = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => colorTags(root.current!), [text, previous, places]);

  return (
    <div ref={root} className="note-text">
      <ReactMarkdown
        remarkPlugins={previous !== undefined ? [...syntax, [remarkChanges, previous]] : places ? [...syntax, [remarkReview, places]] : syntax}
        rehypePlugins={[...(tickable ? [rehypeTasks] : []), ...(tagLinks ? [rehypeTags] : []), rehypeKatex]}
        components={components}
        urlTransform={urlTransform}
      >
        {text}
      </ReactMarkdown>
    </div>
  );
});
