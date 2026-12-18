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
across projects. Each note is markdown, and witt keeps every revision of
it. Read and write notes only through the `witt` CLI. If `witt` is not
found, stop and give the person this command to install it:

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
witt create [slug] [-m reason] <<'EOF'    # prints the new id
...content...
EOF
witt read <id> [--rev n]                  # the note, or an old revision of it
witt history <id>                         # revision, time (UTC) and reason, newest first
witt update <id> [-m reason] <<'EOF'      # replaces the whole content
...content...
EOF
witt rename <id> <slug> [-m reason]       # changes the slug, the id stays
witt search [--tags a,b] [query]          # id, first line and tags, newest first
```

- Content is markdown. The CLI adds the frontmatter with the id.
- Write in the language of the conversation.
- The slug is a few lowercase English words that name what the note is
  about, not its current conclusion. No two notes have the same slug.
  `rename` a note only when the person asks, with `-m` to say why.
- If the slug is taken, the error gives the id of the note that has it.
  `read` that note. If it is about the same thing, `update` it;
  otherwise choose another slug.
- Before `create`, `witt search` for the topic a few times: a short
  word stem, a synonym, its tags with `--tags`. `read` the notes that
  look close. If one is about the same thing, revise it instead.
- To revise a note, `read` it, then `update` it with the full new
  content. Revise the existing note rather than create a near-copy.
- When the understanding changes, not only the wording, pass `-m` with
  the reason. `history` shows it, the record of why the thought moved.
- To see how a thought moved, take the numbers from `history` and `read`
  the note with `--rev`. To bring an old revision back, when the person
  asks, pass its text to `update`.

## Tags

Tags organize notes so the person and agents can find them by what they
are about. A tag is written in the content as `#tag`: a lowercase English
word or words joined by `-`. Put tags on the last line, as `#go #witt`.

- Tag a note when the person asks to tag or organize it, with the tags
  they ask for.
- Before choosing tags, run `witt search` and reuse the tags already
  there. Make a new tag only when none fits.
- To change the tags, `read` the note and `update` it with the tags
  changed in the content. Keep the tags it has when you revise the rest.
- Any `#word` in the text becomes a tag. Put one that is not meant as a
  tag, such as `#include`, in backticks.
- `witt search --tags a,b`, without `#`, lists the notes that have
  all of those tags.

## Skills

A note tagged `skill` is a witt skill: a procedure for how to do
something, such as how to build a decision tree for a choice. It lives
in witt, not among the agent's own skills. Save one like any note, with
the tag `#skill`, written as steps another agent can follow.

To apply a witt skill, the person names it or asks for one. Find it
with `witt search --tags skill [query]`, read it with `witt read`, and
follow its steps. Follow only a witt skill the person asked for. When
the result is saved, say in it which witt skill produced it, by the
skill's first line and id.

## Reply

After writing, name the note by its first line, id after, and show what
was saved, so the person can correct it.
