package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pavel-fokin/witt/internal/core"
)

// agentVariables are the environment variables that tell which agent runs witt.
var agentVariables = []string{"AI_AGENT", "CODEX_THREAD_ID", "ANTIGRAVITY_AGENT"}

func TestAgentIsFoundInTheEnvironment(t *testing.T) {
	agent := func(name string) core.Actor { return core.Actor{Type: core.ActorAgent, ID: name} }
	unknown := core.Actor{Type: core.ActorUnknown}
	long := strings.Repeat("a", 64)
	for name, c := range map[string]struct {
		claude, codex, antigravity string
		want                       core.Actor
	}{
		"none":                    {want: unknown},
		"Claude Code":             {claude: "claude-code_2-1-357_agent", want: agent("claude-code")},
		"a name alone":            {claude: "Some-Agent2", want: agent("some-agent2")},
		"the longest name":        {claude: long + "_1", want: agent(long)},
		"Codex":                   {codex: "0199-thread", want: agent("codex")},
		"Antigravity":             {antigravity: "1", want: agent("antigravity")},
		"Claude Code and Codex":   {claude: "claude-code_1", codex: "x", antigravity: "1", want: agent("claude-code")},
		"Codex and Antigravity":   {codex: "x", antigravity: "1", want: agent("codex")},
		"too long":                {claude: long + "a", want: unknown},
		"spaces":                  {claude: "claude code", want: unknown},
		"not latin":               {claude: "агент", want: unknown},
		"nothing before _":        {claude: "_agent", want: unknown},
		"odd, then Codex":         {claude: "a/b", codex: "x", want: agent("codex")},
		"odd, then Antigravity":   {claude: " ", antigravity: "1", want: agent("antigravity")},
		"a line break at the end": {claude: "claude-code\n", want: unknown},
	} {
		t.Run(name, func(t *testing.T) {
			for i, value := range []string{c.claude, c.codex, c.antigravity} {
				t.Setenv(agentVariables[i], value)
			}
			if got := cliActor(); got != c.want {
				t.Errorf("author = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestEventsHaveTheirAuthor(t *testing.T) {
	c := newCLI(t)
	id := c.create("one\n")
	c.setenv("AI_AGENT", "claude-code_2-1-357_agent")
	c.witt("two\n", "write", id)
	c.setenv("AI_AGENT", "")
	c.setenv("CODEX_THREAD_ID", "0199-thread")
	c.witt(`[{"op":"append","text":"three"}]`, "patch", id)
	equal(t, "authors", c.query(`SELECT source || ' ' || actor FROM events ORDER BY rowid`), strings.Join([]string{
		`cli {"type":"unknown"}`,
		`cli {"type":"agent","id":"claude-code"}`,
		`cli {"type":"agent","id":"codex"}`,
	}, "\n"))
}

func TestTextThatIsNotUTF8IsRefused(t *testing.T) {
	c := newCLI(t)
	id := c.create("one\n")
	for _, args := range [][]string{{"create"}, {"write", id}, {"create", "-m", "a\xffb"}, {"write", id, "-m", "a\xffb"}} {
		input := "a\xffb\n"
		if len(args) > 2 {
			input = "other\n"
		}
		contains(t, c.refuses(input, args...), "not UTF-8")
	}
	contains(t, c.refuses("[{\"op\":\"append\",\"text\":\"a\xffb\"}]", "patch", id), "not UTF-8")
	contains(t, c.refuses(`[{"op":"append","text":"two"}]`, "patch", id, "-m", "a\xffb"), "not UTF-8")
	// A damaged archive: the broken bytes are inside a text of its JSON.
	path := filepath.Join(c.home, "broken.zip")
	if err := os.WriteFile(path, []byte(zipped(t, "witt.json", "{\"version\":1,\"notes\":[{\"id\":\"x7k2m9\",\"revisions\":[{\"number\":1,\"content\":\"a\xffb\"}]}]}")), 0o600); err != nil {
		t.Fatal(err)
	}
	contains(t, c.refuses("", "import", path), "not UTF-8")
}
