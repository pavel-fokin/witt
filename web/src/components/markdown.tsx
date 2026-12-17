import { memo, useLayoutEffect, useRef } from "react";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import { remarkChanges } from "../changes";
import { colorTags } from "../tags";

const components: Components = {
  a: ({ node: _, href, ...props }) => {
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

/** Renders GitHub-flavoured markdown; raw HTML in the text stays text. With `previous`, shows what changed since that text. */
export const Markdown = memo(function Markdown({ text, previous }: { text: string; previous?: string }) {
  const root = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => colorTags(root.current!), [text, previous]);

  return (
    <div ref={root} className="note-text">
      <ReactMarkdown remarkPlugins={previous === undefined ? [remarkGfm] : [remarkGfm, [remarkChanges, previous]]} components={components}>
        {text}
      </ReactMarkdown>
    </div>
  );
});
