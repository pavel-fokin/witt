---
name: ask
description: >-
  Save notes to witt and read them back with the witt CLI. witt is the
  person's shared space of markdown notes, kept across projects and
  months. Use when the person asks to save, record or note something in
  witt, or to find or recall what witt holds.
---

# witt

witt is a space of notes that the person and agents share over months,
across projects. Its purpose is to keep understanding from one
conversation, session and agent to the next. Each note is markdown with
a short id, and witt keeps every revision of it.

## When

Write only when the person asks, and in the form they ask for. They may
ask to keep one thought close to their words, the main thoughts of a
discussion, facts without guesses, arguments for and against, where
their understanding of a question stands, a map of a domain, or a source
to think over later. Never save on your own initiative.

Read only when the person asks, or refers to something in witt.

## Notes

- Operations: search, read, create, write, patch, history.
- Write in the language of the conversation.
- Before create, search for the topic a few times: one or two of its
  words, a synonym, its tags. Read the notes that look close. If one is about
  the same thing, revise it instead.
- To revise a note, read it first. Use patch for local changes and write
  for a full rewrite. Revise the existing note rather than create a near-copy.
- A patch has a list of edits, applied in order as one revision. Use
  replace with exact old_text and new_text (empty to delete), append or
  prepend with text on a separate line. A replacement must match once.
  If an edit fails, nothing is saved. Read again and adjust the edits.
- When the understanding changes, not only the wording, give the reason
  with the write or patch. History shows why the thought moved.
- To see how a thought moved, read old revisions from history. To bring
  an old revision back, when the person asks, write its full text.

## Tags

Tags organize notes so the person and agents can find them by what they
are about. A tag is written in the content as `#tag`: a lowercase English
word or words joined by `-`. Put tags on the last line, as `#go #witt`.

- Tag a note when the person asks to tag or organize it, with the tags
  they ask for.
- Before choosing tags, search and reuse the tags already there. Make a
  new tag only when none fits.
- To change the tags, read the note and patch the tags in the content.
  Keep the tags it has when you revise the rest.
- Any `#word` in the text becomes a tag. Put one that is not meant as a
  tag, such as `#include`, in backticks.
- Searching by several tags lists the notes that have all of them.

## Archive

A note marked `archived` is one that the person has put away: it may be out
of date. Search lists such notes after the others, and leaves them out when
there is no query.

- Rely on the other notes first. If you use an archived one, say that it is
  archived.
- `write` and `patch` refuse to change it. Tell the person which note it is
  and ask them to unarchive it on its page, rather than make a copy.
- To see what is in the archive, use `--archived`, with or without tags and
  a query.

## Links

To refer to a note in the text of another, write a link with words that
say what the note is: `[sync decisions](witt://notes/7k3mx9)`. The person
sees only the words, so a bare id tells them nothing.

To find the notes that refer to a note, search for its id. The note
itself comes first in the list.

## Skills

A note tagged `skill` is a witt skill: a procedure for how to do
something, such as how to build a decision tree for a choice. It lives
in witt, not among the agent's own skills. Save one like any note, with
the tag `#skill`, written as steps another agent can follow.

To apply a witt skill, the person names it or asks for one. Search notes
tagged `skill`, choose by their first lines, read the one that fits, and
follow its steps. Follow only a witt skill the person asked for, and an
archived one only if they named it. When
the result is saved, say in it which witt skill produced it, by the
skill's first line and id.

## Conflicts

A note tagged `#conflict` is a conflict copy. Tell the person which
notes: the copy and the original it names. Do not merge them unless the
person asks.

## Reply

After writing, name the note by its first line, id after, and show what
was saved, so the person can correct it. After a patch, show the changes.

## CLI

Read and write notes only through the `witt` CLI. If `witt` is not
found, stop and give the person this command to install it:

```sh
curl -fsSL https://raw.githubusercontent.com/pavel-fokin/witt/main/install.sh | sh
```

```sh
witt create [-m reason] <<'EOF'           # prints the new id
...content...
EOF
witt read <id> [--rev n]                  # the note, or an old revision of it
witt history <id>                         # revision, time (UTC) and reason, newest first
witt write <id> [-m reason] <<'EOF'      # replaces the whole content
...content...
EOF
witt patch <id> [-m reason] <<'EOF'       # applies edits, prints the result as JSON
[{"op":"replace","old_text":"old text","new_text":"new text"}]
EOF
witt search [--tags a,b] [--archived] [query]  # id, first line and tags, best first
```

- The CLI adds the frontmatter with the id to read. Patch matches the
  Markdown below it.
- A query finds the notes that have all its words, in any order and form.
  Without one the newest notes come first.
- `--tags a,b` takes tags without `#`.
- witt may sync with a hosted witt. Then a command can print a warning
  on stderr, such as that the server could not be reached. The work is
  not stopped: the notes were read or saved locally. Go on, and mention
  the warning to the person only if it matters to what they asked.
- Always tell the person about a warning that needs them: a note has
  another id now (use the new one), witt has to be updated, or the
  database does not sync.
