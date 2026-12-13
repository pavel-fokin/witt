---
name: witt
description: >-
  Save notes to witt and read them back with the witt CLI. witt is the
  person's shared space of markdown notes, kept across projects and
  months. Use when the person asks to save, record or note something in
  witt, or to find or recall what witt holds.
---

# witt

witt is a space of notes that the person and agents share over months,
across projects. Each note is a markdown file in `~/.witt/notes`, and
every change is a git commit. Read and write notes only through the
`witt` CLI. If `witt` is not found, stop and give the person this
command to install it:

```sh
curl -fsSL https://raw.githubusercontent.com/pavel-fokin/witt/main/install.sh | sh
```

## When

Write only when the person asks, and in the form they ask for. They may
ask to keep one thought close to their words, the main thoughts of a
discussion, facts without guesses, arguments for and against, where
their understanding of a question stands, a map of a domain, or a source
to think over later. Never save on your own initiative.

Read only when the person asks, or refers to something in witt.

## Commands

```sh
witt create [slug] [-m reason] <<'EOF'   # prints the new id
...content...
EOF
witt get <id>
witt update <id> [-m reason] <<'EOF'     # replaces the whole content
...content...
EOF
witt search [query]                       # id and first line, newest first
```

- Content is markdown. The CLI adds the frontmatter with the id.
- Write in the language of the conversation.
- The slug is a few lowercase English words. It is set once and never
  changes, so name what the note is about, not its current conclusion.
- To revise a note, `get` it, then `update` it with the full new
  content. Revise the existing note rather than create a near-copy.
- When the understanding changes, not only the wording, pass `-m` with
  the reason. It becomes the commit message, the record of why the
  thought moved.

## Reply

After writing, name the note by its first line, id after, and show what
was saved, so the person can correct it.
