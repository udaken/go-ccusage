package loader

import "testing"

func TestExtractProject(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"/home/u/.claude/projects/myproj/sess-1/chat.jsonl", "myproj"},
		{"/home/u/.claude/projects/-my-subdir-proj/sess-1/chat.jsonl", "-my-subdir-proj"},
		{"/home/u/.claude/unexpected/chat.jsonl", "unknown"},
	}
	for _, c := range cases {
		if got := ExtractProject(c.path); got != c.want {
			t.Errorf("ExtractProject(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

func TestExtractSessionKey(t *testing.T) {
	project, session := ExtractSessionKey("/root/.claude", "/root/.claude/projects/myproj/sess-1/chat.jsonl")
	if project != "myproj" || session != "sess-1" {
		t.Errorf("got (%q,%q), want (myproj,sess-1)", project, session)
	}
}
