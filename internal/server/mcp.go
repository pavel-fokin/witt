package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"runtime/debug"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

// mcpInstructions and the descriptions of the tools say what witt is and what
// the tools do. They do not tell an agent when or how to use them: that is up to
// the person.
const mcpInstructions = `witt keeps markdown notes that a person shares with their agents, across conversations and projects.

- A note has a 6-character id. Its first line is its title.
- Every change makes a new revision. Earlier ones can still be read.
- #word in the text is a tag, unless it is in backticks.
- [words](witt://notes/<id>) is a link to a note. A search for an id also finds the notes that link to it.
- A note can be shared between people. shared_by is the other person whose note it is, and shared_with are the other people who have it. They and their agents read and change the same note.`

type searchArgs struct {
	Query string   `json:"query,omitempty" jsonschema:"words to find, or the id of a note"`
	Tags  []string `json:"tags,omitempty" jsonschema:"tags, without #"`
}

type searchResult struct {
	Notes []foundNote `json:"notes"`
}

type foundNote struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Tags    []string `json:"tags"`
	Excerpt string   `json:"excerpt,omitempty" jsonschema:"the part of the text that fits the query best"`
	whoShares
}

// whoShares is sharingJSON for an agent.
type whoShares struct {
	SharedBy   string   `json:"shared_by,omitempty" jsonschema:"the other person whose note this is"`
	SharedWith []string `json:"shared_with,omitempty" jsonschema:"the other people with whom the note is shared"`
}

type readArgs struct {
	ID       string `json:"id" jsonschema:"id of the note"`
	Revision int    `json:"revision,omitempty" jsonschema:"number of an earlier revision, the latest if left out"`
}

type noteText struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	Content  string `json:"content"`
	whoShares
}

type createArgs struct {
	Content string `json:"content" jsonschema:"the text in markdown"`
	Reason  string `json:"reason,omitempty" jsonschema:"why the note is made, for the history"`
}

type patchArgs struct {
	ID       string     `json:"id" jsonschema:"id of the note"`
	Revision int        `json:"revision" jsonschema:"number of the revision that the edits are for"`
	Edits    []editArgs `json:"edits" jsonschema:"the changes, made in this order"`
	Reason   string     `json:"reason,omitempty" jsonschema:"why the note changes, for the history"`
}

// editArgs is a core.Edit with descriptions.
type editArgs struct {
	Op      string  `json:"op" jsonschema:"replace, append or prepend"`
	OldText *string `json:"old_text,omitempty" jsonschema:"for replace: text that is in the note exactly once"`
	NewText *string `json:"new_text,omitempty" jsonschema:"for replace: the text to put there, empty to delete"`
	Text    *string `json:"text,omitempty" jsonschema:"for append and prepend: the new last or first lines"`
}

type writeArgs struct {
	ID       string `json:"id" jsonschema:"id of the note"`
	Revision int    `json:"revision" jsonschema:"number of the revision that the new text replaces"`
	Content  string `json:"content" jsonschema:"the whole new text in markdown"`
	Reason   string `json:"reason,omitempty" jsonschema:"why the note changes, for the history"`
}

// savedNote is the note after a change, without the text, which the agent has.
type savedNote struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
}

type historyArgs struct {
	ID string `json:"id" jsonschema:"id of the note"`
}

type historyResult struct {
	Revisions []pastRevision `json:"revisions"`
}

type pastRevision struct {
	Revision int        `json:"revision"`
	Time     string     `json:"time"`
	Author   core.Actor `json:"author"`
	Person   string     `json:"person,omitempty" jsonschema:"the other person whose agent the author is"`
	Reason   string     `json:"reason,omitempty"`
}

// mcpHandler returns the handler of the MCP server, to be served at /mcp. It
// acts on the App that the request carries, see withApp, as a program does.
func mcpHandler() http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "witt", Version: "1.0.0"}, &mcp.ServerOptions{
		Instructions: mcpInstructions,
		// The tools never change while the server runs, and it sends no logs.
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
	})
	reads := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}
	adds := &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)}
	changes := &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)}

	addTool(server, "search", "Find notes that have all the words, in any order and form, best first. Without a query, newest first. With tags, only notes that have all of them.", reads, searchTool)
	addTool(server, "read", "Get the text of a note and its revision number, or the text of an earlier revision.", reads, readTool)
	addTool(server, "history", "List the revisions of a note with time, author and reason, newest first.", reads, historyTool)
	addTool(server, "create", "Make a new note.", adds, createTool)
	addTool(server, "patch", "Change parts of a note as one revision: replace text that occurs exactly once, append, or prepend. If one edit fails, nothing is saved. Fails if the note has changed since the given revision.", changes, patchTool)
	addTool(server, "write", "Replace the whole text of a note. Fails if the note has changed since the given revision.", changes, writeTool)

	return refuseBatch(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		// checkHost has done this, and knows the public host: behind a proxy on
		// the same computer, the SDK would refuse it.
		DisableLocalhostProtection: true,
	}))
}

// refuseBatch refuses a body with several requests, which only old versions of
// the protocol have: the SDK keeps all the answers in memory until the last one,
// so that a small batch of reads could use up the memory of the server.
func refuseBatch(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := bufio.NewReader(r.Body)
		first, err := body.ReadByte()
		for err == nil && strings.IndexByte(" \t\r\n", first) >= 0 {
			first, err = body.ReadByte()
		}
		if err == nil {
			_ = body.UnreadByte() // cannot fail right after a read
		}
		if first == '[' {
			write(w, http.StatusBadRequest, errorJSON{"Send one request at a time, not a batch."})
			return
		}
		r.Body = struct {
			io.Reader
			io.Closer
		}{body, r.Body}
		next.ServeHTTP(w, r)
	})
}

var errToolFailed = errors.New("Something went wrong.")

// addTool adds a tool that runs fn on the App of the request. An error meant for
// a person is given to the agent, any other is logged.
func addTool[In, Out any](server *mcp.Server, name, description string, hints *mcp.ToolAnnotations, fn func(context.Context, *app.App, In) (Out, error)) {
	tool := &mcp.Tool{Name: name, Description: description, Annotations: hints}
	mcp.AddTool(server, tool, func(ctx context.Context, r *mcp.CallToolRequest, args In) (result *mcp.CallToolResult, out Out, err error) {
		// The SDK runs a tool in a goroutine of its own, where a panic would stop
		// the whole server.
		defer func() {
			if p := recover(); p != nil {
				log.Printf("%s tool panicked: %v\n%s", name, p, debug.Stack())
				err = errToolFailed
			}
		}()
		// The decoder has replaced broken bytes.
		if !utf8.Valid(r.Params.Arguments) {
			return nil, out, core.Errorf(core.Invalid, "The arguments are not UTF-8.")
		}
		out, err = fn(ctx, ctx.Value(appKey{}).(*app.App), args)
		if _, ok := errors.AsType[core.Error](err); err != nil && !ok {
			log.Printf("%s tool failed: %v", name, err)
			err = errToolFailed
		}
		if err != nil {
			return nil, out, err
		}
		result, err = textResult(out)
		return result, out, err
	})
}

// textResult gives the output as JSON text, for the clients that do not read the
// structured output. The SDK would do it with <, > and & escaped, which an agent
// could take for the text of the note.
func textResult(out any) (*mcp.CallToolResult, error) {
	var text bytes.Buffer
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(out); err != nil {
		return nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: strings.TrimSpace(text.String())}}}, nil
}

func searchTool(ctx context.Context, a *app.App, args searchArgs) (searchResult, error) {
	tags, err := core.ParseTags(strings.Join(args.Tags, ","))
	if err != nil {
		return searchResult{}, err
	}
	found, err := a.Search(ctx, args.Query, tags)
	if err != nil {
		return searchResult{}, err
	}
	shared, err := a.Shared(ctx)
	if err != nil {
		return searchResult{}, err
	}
	return searchResult{each(found, func(f core.Found) foundNote {
		return foundNote{f.ShortID, f.Title(), tagsOf(f.Tags), f.Excerpt, whoShares(toSharing(shared[f.ID]))}
	})}, nil
}

func readTool(ctx context.Context, a *app.App, args readArgs) (noteText, error) {
	id := core.NoteID(args.ID)
	var note core.Note
	var err error
	if args.Revision == 0 {
		note, err = a.Read(ctx, id)
	} else {
		note, _, err = a.Revision(ctx, id, args.Revision)
	}
	if err != nil {
		return noteText{}, err
	}
	shared, err := a.Shared(ctx)
	if err != nil {
		return noteText{}, err
	}
	// The note is given whether or not that can be recorded.
	_ = a.RecordRead(ctx, note.ShortID, note.Revision)
	return noteText{note.ShortID, note.Revision, note.Content, whoShares(toSharing(shared[note.ID]))}, nil
}

func historyTool(ctx context.Context, a *app.App, args historyArgs) (historyResult, error) {
	revisions, err := a.History(ctx, core.NoteID(args.ID))
	if err != nil {
		return historyResult{}, err
	}
	return historyResult{each(revisions, func(r core.Revision) pastRevision {
		s := toRevisionSummary(r)
		return pastRevision{s.Number, s.CreatedAt, s.Actor, s.Person, s.Reason}
	})}, nil
}

func createTool(ctx context.Context, a *app.App, args createArgs) (savedNote, error) {
	note, err := a.Create(ctx, args.Content, args.Reason)
	return savedNote{note.ShortID, note.Revision}, err
}

func patchTool(ctx context.Context, a *app.App, args patchArgs) (savedNote, error) {
	if args.Revision < 1 {
		return savedNote{}, errNoRevision
	}
	edits := each(args.Edits, func(e editArgs) core.Edit { return core.Edit(e) })
	result, err := a.Patch(ctx, core.NoteID(args.ID), app.Base{Revision: args.Revision}, edits, args.Reason)
	return savedNote{result.ID, result.Revision}, err
}

func writeTool(ctx context.Context, a *app.App, args writeArgs) (savedNote, error) {
	if args.Revision < 1 {
		return savedNote{}, errNoRevision
	}
	note, err := a.Write(ctx, core.NoteID(args.ID), app.Base{Revision: args.Revision}, args.Content, args.Reason)
	return savedNote{note.ShortID, note.Revision}, err
}
