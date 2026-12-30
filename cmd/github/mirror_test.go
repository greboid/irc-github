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

func Test_forgejo_mirroredUsers(t *testing.T) {
	const url = "https://forgejo.example/user/repo/"
	issue := func(marker string) string {
		return `"issue":{"title":"Title","html_url":"` + url + `issues/16","body":"` + marker + `"}`
	}
	pull := func(marker string, extra string) string {
		return `"pull_request":{"number":16,"title":"Title","user":{"login":"owner"},"html_url":"` + url + `pulls/16","body":"` + marker + `"` + extra + `}`
	}
	const (
		open       = `<!-- emberrelay number=25 state=open author=alice -->`
		openPull   = `<!-- emberrelay number=25 state=open head=abc author=dependabot[bot] -->`
		closed     = `<!-- emberrelay number=25 state=closed author=alice closed-by=carol -->`
		closedPull = `<!-- emberrelay number=25 state=closed head=abc author=alice closed-by=carol -->`
	)
	tests := []struct {
		name, eventType, action, item, want string
	}{
		{"issue opened", "issues", "opened", issue(open),
			"[user/repo] alice create issue: Title -  " + url + "issues/16"},
		{"issue closed on github", "issues", "closed", issue(closed),
			"[user/repo] carol closed issue Title - " + url + "issues/16"},
		{"issue closed on forgejo", "issues", "closed", issue(open),
			"[user/repo] owner closed issue Title - " + url + "issues/16"},
		{"comment from github", "issue_comment", "created", issue(open) + `,"comment":{"body":"<!-- emberrelay comment=comment-1 author=bob -->"}`,
			"[user/repo] bob commented on issue Title - " + url + "issues/16"},
		{"comment on forgejo", "issue_comment", "created", issue(open) + `,"comment":{"body":"hello"}`,
			"[user/repo] owner commented on issue Title - " + url + "issues/16"},
		{"pull request opened", "pull_request", "opened", pull(openPull, ""),
			"[user/repo] dependabot[bot] opened PR #16: Title - " + url + "pulls/16"},
		{"pull request closed on github", "pull_request", "closed", pull(closedPull, ""),
			"[user/repo] carol closed PR #16 from alice: Title - " + url + "pulls/16"},
		{"pull request merged on forgejo", "pull_request", "closed", pull(openPull, `,"merged":true,"merged_by":{"login":"owner"}`),
			"[user/repo] owner merged PR #16 from dependabot[bot]: Title - " + url + "pulls/16"},
		{"marker without users", "issues", "opened", issue(`<!-- emberrelay number=25 state=open -->`),
			"[user/repo] owner create issue: Title -  " + url + "issues/16"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &recordingSender{}
			g := &forgejoWebhookHandler{gh: &githubWebhookHandler{sender: client}}
			body := fmt.Sprintf(`{"action":"%s","repository":{"full_name":"user/repo"},"sender":{"login":"owner"},%s}`, tt.action, tt.item)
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
