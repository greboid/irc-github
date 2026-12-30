package main

import (
	"fmt"
	"testing"
)

func Test_forgejo_mirroredItemLinks(t *testing.T) {
	const (
		issueMarker = `<!-- emberrelay number=25 state=open -->\n\n_Copied from github_`
		pullMarker  = `<!-- emberrelay number=25 state=open head=abc123 -->`
	)
	toGithub := []rewriteRule{{from: "https://forgejo.example/", to: "https://github.com/"}}
	issue := func(path string, body string) string {
		return fmt.Sprintf(`"issue":{"title":"Title","html_url":"https://forgejo.example/user/repo/%s","body":"%s"}`, path, body)
	}
	pull := func(body string) string {
		return fmt.Sprintf(`"pull_request":{"number":16,"title":"Title","user":{"login":"bob"},"html_url":"https://forgejo.example/user/repo/pulls/16","body":"%s"}`, body)
	}
	tests := []struct {
		name      string
		eventType string
		action    string
		rules     []rewriteRule
		item      string
		want      string
	}{
		{"issue", "issues", "opened", toGithub, issue("issues/16", issueMarker),
			"[user/repo] bob create issue: Title -  https://github.com/user/repo/issues/25"},
		{"issue comment", "issue_comment", "created", toGithub, issue("issues/16", issueMarker),
			"[user/repo] bob commented on issue Title - https://github.com/user/repo/issues/25"},
		{"pull request comment", "issue_comment", "created", toGithub, issue("pulls/16", pullMarker),
			"[user/repo] bob commented on issue Title - https://github.com/user/repo/pull/25"},
		{"pull request", "pull_request", "opened", toGithub, pull(pullMarker),
			"[user/repo] bob opened PR #25: Title - https://github.com/user/repo/pull/25"},
		{"links not rewritten", "pull_request", "opened", nil, pull(pullMarker),
			"[user/repo] bob opened PR #16: Title - https://forgejo.example/user/repo/pulls/16"},
		{"marker not at start", "issues", "opened", toGithub, issue("issues/16", "quoted "+issueMarker),
			"[user/repo] bob create issue: Title -  https://github.com/user/repo/issues/16"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &recordingSender{}
			g := &forgejoWebhookHandler{gh: &githubWebhookHandler{sender: client, rewriteRules: tt.rules}}
			body := fmt.Sprintf(`{"action":"%s","repository":{"full_name":"user/repo"},"sender":{"login":"bob"},%s}`, tt.action, tt.item)
			if err := g.handleWebhook(tt.eventType, []byte(body)); err != nil {
				t.Fatal(err)
			}
			if len(client.messages) != 1 || client.messages[0] != tt.want {
				t.Errorf("messages = %q, want %q", client.messages, tt.want)
			}
		})
	}
}

type recordingSender struct {
	messages []string
}

func (r *recordingSender) SendChannelMessage(_ string, messages ...string) error {
	r.messages = append(r.messages, messages...)
	return nil
}
