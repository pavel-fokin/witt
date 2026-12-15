#!/usr/bin/env bash
# Check a witt binary against tests/cli.md.
#
#   tests/cli.sh <path to witt> [test name...]
#
# Every test gets its own empty HOME and WITT_HOME, so real notes are safe.
set -uo pipefail

[ $# -gt 0 ] || { echo "usage: tests/cli.sh <path to witt> [test name...]" >&2; exit 2; }
[ -x "$1" ] || { echo "not an executable: $1" >&2; exit 2; }
WITT=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
shift

witt() { "$WITT" "$@"; }

fail() { echo "    $*" >&2; exit 1; }

# eq <got> <want> [what]
eq() { [ "$1" = "$2" ] || fail "${3:-value}: got '$1', want '$2'"; }

# has <text> <piece>
has() { case $1 in *"$2"*) ;; *) fail "no '$2' in '$1'" ;; esac; }

lacks() { case $1 in *"$2"*) fail "unexpected '$2' in '$1'" ;; esac; }

# note <file name> <printf format>: write a file into notes/ by hand.
note() { mkdir -p "$NOTES"; printf -- "$2" >"$NOTES/$1"; }

# age <file name> <day>: set the file's modification time.
age() { touch -t "202001${2}1200" "$NOTES/$1"; }

file_of() { (cd "$NOTES" && ls | grep "^$1"); }
log() { git -C "$WITT_HOME" log --format=%s; }
commits() { log | wc -l | tr -d ' '; }
snapshot() { [ ! -d "$NOTES" ] || (cd "$NOTES" && ls && cat ./*.md 2>/dev/null) || true; }
ids() { cut -f 1 | tr '\n' ' ' | sed 's/ $//'; }

# refuses <witt arguments...>: fails with a message and leaves the notes alone.
refuses() {
  local before err code=0
  before=$(snapshot)
  err=$(witt "$@" 2>&1 >/dev/null) || code=$?
  [ "$code" -ne 0 ] || fail "accepted: witt $*"
  [ -n "$err" ] || fail "no message on stderr: witt $*"
  eq "$(snapshot)" "$before" "notes after a refused command"
}

### commands

test_help() {
  local c
  for c in help -h --help; do has "$(witt $c)" "search"; done
}

test_usage_errors() {
  ! witt >/dev/null 2>&1 || fail "accepted no command"
  refuses bogus
  refuses read
  refuses read a b
  refuses rename a
  refuses rename a b c
  refuses create a b <<<x
  refuses create --bogus <<<x
  refuses create -m <<<x
  refuses create --tags <<<x
  refuses update <<<x
  refuses search --bogus
}

test_options_go_anywhere() {
  local a b
  a=$(echo one | witt create -m why --tags x first)
  b=$(echo two | witt create second -m why --tags x)
  eq "$(file_of "$a")" "$a-first.md"
  eq "$(file_of "$b")" "$b-second.md"
  eq "$(witt search one --tags x | ids)" "$a"
  eq "$(witt search --tags x one | ids)" "$a"
}

### create

test_create() {
  local id
  id=$(printf '# Title\n\nText.\n' | witt create some-slug)
  [[ $id =~ ^[a-z0-9]{5}$ ]] || fail "bad id: $id"
  eq "$(file_of "$id")" "$id-some-slug.md"
  eq "$(witt read "$id")" "$(printf -- '---\nid: %s\n---\n\n# Title\n\nText.' "$id")"
}

test_create_without_slug() {
  local id
  id=$(echo text | witt create)
  eq "$(file_of "$id")" "$id.md"
}

test_create_makes_slug() {
  local id name
  id=$(echo text | witt create '  Some, BIG idea! ')
  eq "$(file_of "$id")" "$id-some-big-idea.md"
  id=$(echo text | witt create aaaaaaaaa-aaaaaaaaa-aaaaaaaaa-aaaaaaaaa-aaaaaaaaa)
  name=$(file_of "$id")
  [ ${#name} -le 49 ] || fail "slug too long: $name"
  case $name in *-.md) fail "slug ends with -: $name" ;; esac
}

test_create_trims_blank_lines() {
  local id
  id=$(printf '\n \n  indented\n\nend\n\n\n' | witt create)
  eq "$(witt read "$id"; echo .)" "$(printf -- '---\nid: %s\n---\n\n  indented\n\nend\n.' "$id")"
}

test_create_refuses_no_content() {
  refuses create </dev/null
  refuses create <<<$'\n  \n'
}

test_create_drops_frontmatter_with_id() {
  local id out
  id=$(printf -- '---\nid: zzzzz\ntags: [old]\n---\n\ntext\n' | witt create)
  out=$(witt read "$id")
  has "$out" "id: $id"
  lacks "$out" zzzzz
  lacks "$out" old
}

test_create_keeps_block_without_id() {
  local id
  id=$(printf -- '---\nnot: an id\n---\ntext\n' | witt create)
  has "$(witt read "$id")" "$(printf -- '\n\n---\nnot: an id\n---\ntext')"
  id=$(printf -- '---\nid: never closed\n' | witt create)
  has "$(witt read "$id")" "id: never closed"
}

### read

test_read_prints_file() {
  note hand.md '# By hand\r\n\r\ntext without newline'
  witt read hand >"$HOME/out"
  cmp -s "$HOME/out" "$NOTES/hand.md" || fail "output differs from the file"
}

test_read_unknown() {
  echo text | witt create >/dev/null
  echo outside >"$WITT_HOME/outside.md"
  refuses read nope0
  refuses read ../outside
  refuses read ''
}

test_read_whatever_search_lists() {
  local id
  note 'what [draft].md' '# One\n'
  note 'with space.md' '# Two\n'
  note 'renamed-by-hand.md' '---\nid: abc12\n---\n\n# Three\n'
  note 'заметка.md' '# Four\n'
  eq "$(witt search | wc -l | tr -d ' ')" 4
  witt search | cut -f 1 | while IFS= read -r id; do
    witt read "$id" >/dev/null || fail "can't read '$id'"
  done
  has "$(witt read abc12)" "# Three"
}

### update

test_update() {
  local id out
  id=$(echo 'old text' | witt create slug --tags a,b)
  eq "$(echo 'new text' | witt update "$id")" "$id"
  out=$(witt read "$id")
  has "$out" "new text"
  lacks "$out" "old text"
  eq "$(file_of "$id")" "$id-slug.md"
  eq "$(witt search | cut -f 3)" "a,b"
}

test_update_takes_read_output() {
  local id before
  id=$(echo text | witt create slug --tags a)
  before=$(witt read "$id")
  witt read "$id" | sed 's/text/changed/' | witt update "$id" >/dev/null
  eq "$(witt read "$id")" "${before/text/changed}"
}

test_update_tags() {
  local id
  id=$(echo text | witt create --tags a,b)
  echo text | witt update "$id" --tags c >/dev/null
  eq "$(witt search | cut -f 3)" "c"
  echo text | witt update "$id" --tags "" >/dev/null
  eq "$(witt search | cut -f 3)" ""
}

test_update_keeps_other_fields() {
  local out
  note abc12.md '---\nid: abc12\nsource: a book\ntags: [a]\ndate: 2026-01-02\n---\n\nold\n'
  echo new | witt update abc12 --tags b >/dev/null
  out=$(witt read abc12)
  has "$out" "source: a book"
  has "$out" "date: 2026-01-02"
  has "$out" "new"
  eq "$(witt search | cut -f 3)" "b"
}

test_update_file_without_id() {
  note hand.md '# By hand\n'
  eq "$(echo '# Changed' | witt update hand)" hand
  eq "$(witt read hand)" "$(printf -- '---\nid: hand\n---\n\n# Changed')"
  note fields.md '---\nsource: a book\n---\n\nold\n'
  echo new | witt update fields >/dev/null
  has "$(witt read fields)" "id: fields"
  has "$(witt read fields)" "source: a book"
}

test_update_refuses() {
  local id
  id=$(echo text | witt create)
  refuses update nope0 <<<x
  refuses update "$id" </dev/null
  refuses update "$id" --tags 'bad tag' <<<x
}

### rename

test_rename() {
  local id before
  id=$(echo text | witt create old --tags a)
  before=$(witt read "$id")
  eq "$(witt rename "$id" 'New Slug')" "$id"
  eq "$(file_of "$id")" "$id-new-slug.md"
  eq "$(witt read "$id")" "$before"
}

test_rename_file_without_id() {
  note hand.md '# By hand\n'
  witt rename hand topic >/dev/null
  eq "$(file_of hand)" "hand-topic.md"
  has "$(witt read hand)" "id: hand"
  has "$(witt read hand)" "# By hand"
}

test_rename_keeps_search_order() {
  note one.md '# One\n'; age one.md 01
  note two.md '# Two\n'; age two.md 02
  witt rename one first >/dev/null
  eq "$(witt search | ids)" "two one"
}

test_rename_refuses() {
  note abc12-one.md '---\nid: abc12\n---\n\none\n'
  note abc12-two.md '---\nid: other\n---\n\ntwo\n'
  refuses rename abc12 two
  refuses rename abc12 '!!!'
  refuses rename nope0 slug
}

### tags

test_tags_are_normalized() {
  local id
  id=$(echo text | witt create --tags ' Idea, b-2,,idea ')
  has "$(witt read "$id")" "tags: [idea, b-2]"
  eq "$(witt search | cut -f 3)" "idea,b-2"
}

test_tags_refused() {
  local t
  for t in 'two words' 'a_b' '-a' 'идея' 'a,[b]'; do
    refuses create --tags "$t" <<<text
  done
  refuses search --tags 'a_b'
}

test_tags_as_yaml_list() {
  note abc12.md '---\nid: abc12\ntags:\n  - idea\n  - witt\nsource: a book\n---\n\ntext\n'
  eq "$(witt search | cut -f 3)" "idea,witt"
  eq "$(witt search --tags idea | ids)" "abc12"
  echo text | witt update abc12 --tags new >/dev/null
  eq "$(witt search | cut -f 3)" "new"
  lacks "$(witt read abc12)" "- idea"
  has "$(witt read abc12)" "source: a book"
}

test_tags_that_look_like_other_types() {
  note abc12.md '---\nid: abc12\ntags: [2026, true, null]\n---\n\ntext\n'
  eq "$(witt search | cut -f 3)" "2026,true,null"
}

### frontmatter

test_id_is_text() {
  local id
  for id in 00123 12345 1e100; do
    note "$id-n.md" "---\nid: $id\n---\n\nnote $id\n"
    has "$(witt read "$id")" "note $id"
    echo new | witt update "$id" >/dev/null
    has "$(witt read "$id")" "new"
  done
  eq "$(witt search | cut -f 1 | LC_ALL=C sort | ids)" "00123 12345 1e100"
}

test_crlf() {
  note file.md '---\r\nid: abc12\r\ntags: [a]\r\n---\r\n\r\n# Title\r\n'
  eq "$(witt search)" "$(printf 'abc12\tTitle\ta')"
}

test_unclosed_frontmatter_is_content() {
  note hand.md '---\nid: abc12\n'
  eq "$(witt search | ids)" "hand"
}

test_broken_frontmatter_stops_nothing() {
  local id
  note broken.md '---\nfoo: [unclosed\n  bar: "x\n---\n\ntext\n'
  id=$(echo fine | witt create)
  has "$(witt search | ids)" "$id"
  has "$(witt read "$id")" "fine"
  witt rename "$id" slug >/dev/null
}

### search

test_search_lists_newest_first() {
  note one.md '# One\n'; age one.md 01
  note three.md '---\nid: abc12\ntags: [a, b]\n---\n\n\n## Three\nmore\n'; age three.md 03
  note two.md 'Two\n'; age two.md 02
  eq "$(witt search)" "$(printf 'abc12\tThree\ta,b\ntwo\tTwo\t\none\tOne\t')"
}

test_search_query() {
  note one.md 'a.c is Here\n'
  note two.md 'abc is here\n'
  eq "$(witt search a.c | ids)" "one"
  eq "$(witt search IS here | wc -l | tr -d ' ')" 2
  eq "$(witt search 'here is')" ""
  eq "$(witt search nothing)" ""
}

test_search_ignores_case_in_any_locale() {
  note one.md '# Привет Мир\n'
  eq "$(LC_ALL=C witt search привет | ids)" "one"
  eq "$(LC_ALL=en_US.UTF-8 witt search МИР | ids)" "one"
}

test_search_tags() {
  note one.md '---\ntags: [a, b]\n---\n\none\n'
  note two.md '---\ntags: [a]\n---\n\ntwo\n'
  note three.md '---\ntags: [ab]\n---\n\nthree\n'
  eq "$(witt search --tags a | cut -f 1 | sort | ids)" "one two"
  eq "$(witt search --tags B,a | ids)" "one"
  eq "$(witt search --tags a two | ids)" "two"
}

test_search_empty() {
  eq "$(witt search)" ""
  witt search >/dev/null || fail "search failed with no notes"
  witt search query >/dev/null || fail "search failed with no notes"
}

test_search_skips_other_files() {
  note .hidden.md 'hidden\n'
  note notes.txt 'text\n'
  mkdir -p "$NOTES/folder.md"
  note folder.md/inner.md 'inner\n'
  note one.md 'one\n'
  eq "$(witt search | ids)" "one"
}

### history

test_commit_messages() {
  local id plain
  id=$(echo a | witt create slug)
  echo b | witt update "$id" >/dev/null
  echo c | witt update "$id" -m 'new facts' >/dev/null
  witt rename "$id" other >/dev/null
  witt rename "$id" third -m clearer >/dev/null
  plain=$(echo a | witt create)
  eq "$(log)" "create $plain
rename $id: clearer
rename $id other
update $id: new facts
update $id slug
create $id slug"
}

test_no_change_no_commit() {
  local id
  id=$(echo text | witt create slug)
  echo text | witt update "$id" >/dev/null
  witt rename "$id" slug >/dev/null
  eq "$(commits)" 1 "commits"
}

test_hand_edits_are_synced_first() {
  local id
  id=$(echo text | witt create)
  echo more >>"$NOTES/$(file_of "$id")"
  note hand.md 'by hand\n'
  echo new | witt update "$id" >/dev/null
  eq "$(log | head -n 2)" "update $id
sync: edits made outside witt"
  eq "$(git -C "$WITT_HOME" show --name-only --format= HEAD)" "notes/$(file_of "$id")"
}

test_commits_only_notes() {
  echo text | witt create >/dev/null
  echo private >"$WITT_HOME/other.txt"
  echo text | witt create >/dev/null
  eq "$(git -C "$WITT_HOME" ls-files other.txt)" ""
}

test_commit_identity() {
  echo text | witt create >/dev/null
  eq "$(git -C "$WITT_HOME" log -1 --format='%an <%ae>')" "witt <witt@localhost>"
  git config --global user.name Person
  git config --global user.email person@example.com
  git config --global commit.gpgsign true
  git config --global gpg.program false
  echo text | witt create >/dev/null
  eq "$(git -C "$WITT_HOME" log -1 --format='%an <%ae>')" "Person <person@example.com>"
}

test_default_home() {
  local id
  unset WITT_HOME
  id=$(echo text | witt create)
  [ -f "$HOME/.witt/notes/$id.md" ] || fail "no note in ~/.witt/notes"
}

### run

# Nothing from the caller's git setup may reach the tests.
for v in $(compgen -e GIT_); do unset "$v"; done
unset XDG_CONFIG_HOME
export GIT_CONFIG_NOSYSTEM=1

root=$(mktemp -d)
trap 'rm -rf "${root:?}"' EXIT

[ $# -gt 0 ] || set -- $(declare -F | awk '$3 ~ /^test_/ { print $3 }')
failed=0
for t in "$@"; do
  mkdir -p "$root/$t/home"
  (
    set -e
    export HOME="$root/$t/home" WITT_HOME="$root/$t/witt"
    NOTES="$WITT_HOME/notes"
    cd "$root/$t"
    "$t"
  )
  if [ $? -eq 0 ]; then
    echo "ok    $t"
  else
    echo "FAIL  $t"
    failed=$((failed + 1))
  fi
done
echo "$# tests, $failed failed"
[ "$failed" -eq 0 ]
