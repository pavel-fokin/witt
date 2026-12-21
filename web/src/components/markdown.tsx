import { memo, useLayoutEffect, useRef } from "react";
import ReactMarkdown, { defaultUrlTransform, type Components } from "react-markdown";
import { Link } from "react-router";
import rehypeKatex from "rehype-katex";
import remarkGfm from "remark-gfm";
import remarkMath from "remark-math";
import "katex/dist/katex.min.css";
import { remarkChanges } from "../changes";
import { remarkMarks, type ChangeHistory } from "../markers";
import { pageOf } from "../note-links";
import { colorTags } from "../tags";

const components: Components = {
  a: ({ node: _, href, ...props }) => {
    const page = pageOf(href);
    // The editor takes the address from data-href when the link is pasted there.
    if (page) return <Link to={page} data-href={href} {...props} />;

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

/** Only the links that are safe, and those to notes. */
const urlTransform = (url: string) => (pageOf(url) ? url : defaultUrlTransform(url));

/**
 * Renders GitHub-flavoured markdown, with formulas between $ or $$; raw HTML in the text stays text. With `previous`, shows what changed since that text.
 * With `history`, tells the places that agents changed, for the markers beside them.
 */
export const Markdown = memo(function Markdown({ text, previous, history }: { text: string; previous?: string; history?: ChangeHistory }) {
  const root = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => colorTags(root.current!), [text, previous, history]);

  return (
    <div ref={root} className="note-text">
      <ReactMarkdown
        remarkPlugins={previous !== undefined ? [...syntax, [remarkChanges, previous]] : history ? [...syntax, [remarkMarks, history]] : syntax}
        rehypePlugins={[rehypeKatex]}
        components={components}
        urlTransform={urlTransform}
      >
        {text}
      </ReactMarkdown>
    </div>
  );
});
