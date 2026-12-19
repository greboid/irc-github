package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const (
	zeroID  = "0000000000000000000000000000000000000000"
	oldID   = "1111111111111111111111111111111111111111"
	headID  = "2222222222222222222222222222222222222222"
	mergeID = "3333333333333333333333333333333333333333"
)

var (
	testRepo = Repository{FullName: "user/repo", HtmlURL: "https://git.example/user/repo"}
	bot      = Sender{Login: "bot"}
	human    = Sender{Login: "human"}
)

func githubEvent(kind string, data webhook) event {
	data.Repository = testRepo
	return event{kind: kind, data: data, handler: githubEventHandlers[kind]}
}

func forgejoEvent(kind string, data webhook) event {
	data.Repository = testRepo
	return event{kind: kind, data: data, handler: forgejoEventHandlers[kind]}
}

func testCommit(id string, message string, author string) Commit {
	return Commit{ID: id, Message: message, URL: "https://git.example/c/" + shortID(id), Author: Author{User: author}}
}

func testPR(headRepo string) PullRequest {
	return PullRequest{
		Number: 5, Title: "Bump foo", HtmlURL: "https://git.example/pr/5", User: User{Login: "bot"},
		Head: PullRequestBranch{Ref: "bump", Repo: &Repository{FullName: headRepo}},
		Base: PullRequestBranch{Ref: "master"},
	}
}

func mergedPR(headRepo string) PullRequest {
	pr := testPR(headRepo)
	pr.Merged, pr.MergeCommitSha, pr.MergedBy = true, mergeID, User{Login: "human"}
	return pr
}

func Test_combineEvents(t *testing.T) {
	bump := testCommit(headID, "Bump foo", "bot")
	extra := testCommit(oldID, "Fix tests", "bot")
	mergeCommit := testCommit(mergeID, "Merge pull request 'Bump foo' (#5) from bump into master", "human")
	mergePush := webhook{Sender: human, Pusher: Pusher{Login: "human"}, Refspec: "refs/heads/master", Before: oldID, After: mergeID,
		Commits: []Commit{mergeCommit, bump}}
	run := func(id int64, name string, conclusion string) webhook {
		return webhook{Action: "completed", CheckRun: CheckRun{Name: name, Conclusion: conclusion, HeadSha: headID,
			HtmlURL: "https://git.example/run/" + name, App: App{Name: "Actions"}, CheckSuite: CheckSuite{ID: id, HeadBranch: "master"}}}
	}
	job := func(name string, status string) webhook {
		return webhook{Run: WorkflowRun{ID: 1, WorkflowID: "build.yml", PrettyRef: "main", HtmlURL: "https://git.example/run/1", Repository: testRepo},
			Job: WorkflowJob{Name: name, Status: status, HtmlURL: "https://git.example/job/" + name}}
	}
	pkg := func(version string) webhook {
		return webhook{Action: "created", Sender: bot, Package: &Package{Name: "img", Type: "container", Version: version,
			HtmlURL: "https://git.example/p/img/" + version}}
	}
	tests := []struct {
		name   string
		events []event
		want   []string
	}{
		{
			name: "forgejo pull request opened from new branch",
			events: []event{
				forgejoEvent("create", webhook{Sender: bot, Refspec: "refs/heads/bump", RefType: "branch"}),
				forgejoEvent("push", webhook{Sender: bot, Pusher: Pusher{Login: "bot"}, Refspec: "refs/heads/bump", Before: zeroID, After: headID,
					CompareURL: "https://git.example/compare/a...b", HeadCommit: &bump, Commits: []Commit{bump, extra}, TotalCommits: 10}),
				forgejoEvent("pull_request", webhook{Action: "opened", Sender: bot, PullRequest: testPR("user/repo")}),
			},
			want: []string{"[user/repo] bot opened PR #5: Bump foo - https://git.example/pr/5"},
		},
		{
			name: "github pull request opened keeps commits not described by the title",
			events: []event{
				githubEvent("pull_request", webhook{Action: "opened", Sender: bot, PullRequest: testPR("user/repo")}),
				githubEvent("push", webhook{Sender: bot, Pusher: Pusher{Name: "bot"}, Refspec: "refs/heads/bump", Created: true, Commits: []Commit{bump, extra}}),
				githubEvent("create", webhook{Sender: bot, Refspec: "bump", RefType: "branch"}),
			},
			want: []string{
				"[user/repo] bot opened PR #5: Bump foo - https://git.example/pr/5",
				"  1111111 Fix tests",
			},
		},
		{
			name: "fork branch with the same name is unrelated",
			events: []event{
				githubEvent("create", webhook{Sender: bot, Refspec: "bump", RefType: "branch"}),
				githubEvent("pull_request", webhook{Action: "opened", Sender: bot, PullRequest: testPR("bot/repo")}),
			},
			want: []string{
				"[user/repo] bot created branch bump",
				"[user/repo] bot opened PR #5: Bump foo - https://git.example/pr/5",
			},
		},
		{
			name: "forgejo merge",
			events: []event{
				forgejoEvent("push", mergePush),
				forgejoEvent("pull_request", webhook{Action: "closed", Sender: human, PullRequest: mergedPR("user/repo")}),
				forgejoEvent("delete", webhook{Sender: human, Refspec: "refs/heads/bump", RefType: "branch"}),
			},
			want: []string{"[user/repo] human merged PR #5 from bot into master, branch deleted: Bump foo - https://git.example/pr/5"},
		},
		{
			name: "github merge",
			events: []event{
				githubEvent("pull_request", webhook{Action: "closed", Sender: human, PullRequest: mergedPR("user/repo")}),
				githubEvent("push", mergePush),
				githubEvent("push", webhook{Sender: human, Refspec: "refs/heads/bump", Deleted: true, After: zeroID}),
				githubEvent("delete", webhook{Sender: human, Refspec: "bump", RefType: "branch"}),
			},
			want: []string{"[user/repo] human merged PR #5 from bot into master, branch deleted: Bump foo - https://git.example/pr/5"},
		},
		{
			name: "merge from fork lists commits that were never announced",
			events: []event{
				githubEvent("pull_request", webhook{Action: "closed", Sender: human, PullRequest: mergedPR("bot/repo")}),
				githubEvent("push", webhook{Sender: human, Pusher: Pusher{Name: "human"}, Refspec: "refs/heads/master", After: mergeID,
					Commits: []Commit{extra, bump, mergeCommit}}),
			},
			want: []string{
				"[user/repo] human merged PR #5 from bot into master: Bump foo - https://git.example/pr/5",
				"  1111111 Fix tests (bot)",
			},
		},
		{
			name: "unrelated push and deletion are kept",
			events: []event{
				githubEvent("pull_request", webhook{Action: "closed", Sender: human, PullRequest: mergedPR("user/repo")}),
				githubEvent("push", webhook{Sender: human, Pusher: Pusher{Name: "human"}, Refspec: "refs/heads/master", After: headID, Commits: []Commit{extra}}),
				githubEvent("delete", webhook{Sender: human, Refspec: "other", RefType: "branch"}),
			},
			want: []string{
				"[user/repo] human merged PR #5 from bot into master: Bump foo - https://git.example/pr/5",
				"[user/repo] human pushed 1111111 to master: Fix tests (bot) - https://git.example/c/1111111",
				"[user/repo] human deleted branch other",
			},
		},
		{
			name: "forgejo tag creation and deletion",
			events: []event{
				forgejoEvent("push", webhook{Sender: human, Pusher: Pusher{Login: "human"}, Refspec: "refs/tags/v1", Before: zeroID, After: headID,
					CompareURL: "https://git.example/compare/" + zeroID + "...x", HeadCommit: &bump}),
				forgejoEvent("create", webhook{Sender: human, Refspec: "refs/tags/v1", RefType: "tag"}),
				forgejoEvent("push", webhook{Sender: human, Pusher: Pusher{Login: "human"}, Refspec: "refs/tags/v0", Before: headID, After: zeroID, CompareURL: "https://git.example/"}),
				forgejoEvent("delete", webhook{Sender: human, Refspec: "refs/tags/v0", RefType: "tag"}),
			},
			want: []string{
				"[user/repo] human created tag v1: 2222222 Bump foo (bot) - https://git.example/c/2222222",
				"[user/repo] human deleted tag v0",
			},
		},
		{
			name: "github release with tag",
			events: []event{
				githubEvent("create", webhook{Sender: human, Refspec: "v1", RefType: "tag"}),
				githubEvent("push", webhook{Sender: human, Pusher: Pusher{Name: "human"}, Refspec: "refs/tags/v1", Baserefspec: "refs/heads/master", Created: true}),
				githubEvent("release", webhook{Action: "published", Sender: human, Release: Release{TagName: "v1", Name: "First", HtmlURL: "https://git.example/r/v1"}}),
				githubEvent("release", webhook{Action: "created", Sender: human, Release: Release{TagName: "v1", Name: "First", HtmlURL: "https://git.example/r/v1"}}),
				githubEvent("release", webhook{Action: "released", Sender: human, Release: Release{TagName: "v1", Name: "First", HtmlURL: "https://git.example/r/v1"}}),
			},
			want: []string{"[user/repo] human released First (tag v1) from branch master - https://git.example/r/v1"},
		},
		{
			name: "check suite",
			events: []event{
				githubEvent("check_run", run(1, "build", "failure")),
				githubEvent("check_run", run(1, "lint", "success")),
				githubEvent("check_run", run(1, "deploy", "cancelled")),
				githubEvent("check_suite", webhook{Action: "completed", CheckSuite: CheckSuite{ID: 1, HeadBranch: "master", Conclusion: "failure", App: App{Name: "Actions"}}}),
				githubEvent("check_run", run(2, "other", "failure")),
			},
			want: []string{
				"[user/repo] Actions check suite on branch master failed: build, deploy was cancelled - https://git.example/user/repo/commit/" + headID + "/checks",
				"[user/repo] check run other failed - https://git.example/run/other",
			},
		},
		{
			name: "workflow run with jobs",
			events: []event{
				forgejoEvent("workflow_job_failure", job("test", "failure")),
				forgejoEvent("workflow_job_failure", job("lint", "failure")),
				forgejoEvent("workflow_run_failure", webhook{Run: WorkflowRun{ID: 1, WorkflowID: "build.yml", PrettyRef: "main", Status: "failure"}}),
			},
			want: []string{"[user/repo] workflow build.yml on main failed: test, lint - https://git.example/run/1"},
		},
		{
			name: "workflow run with one job links to the job",
			events: []event{
				forgejoEvent("workflow_run_failure", webhook{Run: WorkflowRun{ID: 1, WorkflowID: "build.yml", PrettyRef: "main", Status: "failure"}}),
				forgejoEvent("workflow_job_failure", job("test", "failure")),
			},
			want: []string{"[user/repo] workflow build.yml on main failed: test - https://git.example/job/test"},
		},
		{
			name: "package tags",
			events: []event{
				forgejoEvent("package", pkg("v1.0")), forgejoEvent("package", pkg("v1")), forgejoEvent("package", pkg("latest")),
			},
			want: []string{"[user/repo] bot published container package img: v1.0, v1, latest - https://git.example/p/img"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := combineEvents(tt.events); !slices.Equal(got, tt.want) {
				t.Errorf("combineEvents() =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func Test_handlePushEvent_noCommits(t *testing.T) {
	push := webhook{Repository: testRepo, Pusher: Pusher{Name: "human"}, Refspec: "refs/heads/x", Before: oldID, After: headID}
	handler := &githubPushHandler{}
	if got := handler.handlePushEvent(push); len(got) != 0 {
		t.Errorf("empty push = %v, want no messages", got)
	}
	want := []string{"[user/repo] human force-pushed branch x to 2222222 - https://git.example/compare/a...b"}
	forced := push
	forced.Forced, forced.CompareLink = true, "https://git.example/compare/a...b"
	if got := handler.handlePushEvent(forced); !slices.Equal(got, want) {
		t.Errorf("github force push = %v, want %v", got, want)
	}
	rewound := push
	rewound.CompareURL = "https://git.example/compare/a...b"
	if got := handler.handlePushEvent(rewound); !slices.Equal(got, want) {
		t.Errorf("forgejo rewind = %v, want %v", got, want)
	}
}

func Test_commitLines_wrapsWithoutLosingCommits(t *testing.T) {
	var commits []Commit
	for i := range 20 {
		commits = append(commits, testCommit(fmt.Sprintf("%07d", i), strings.Repeat("x", 60), "human"))
	}
	lines := commitLines(commits, 3, "human")
	joined := strings.Join(lines, "\n")
	for _, line := range lines {
		if len(line) > maxLineLength {
			t.Errorf("line is %d bytes, want at most %d", len(line), maxLineLength)
		}
	}
	for _, commit := range commits {
		if !strings.Contains(joined, commit.ID) {
			t.Errorf("commit %s is missing", commit.ID)
		}
	}
	if !strings.HasSuffix(joined, "and 3 more") {
		t.Error("omitted commits are not mentioned")
	}
}

func Test_shortenRepo(t *testing.T) {
	tests := []struct{ owner, message, want string }{
		{"", "[user/repo] x", "[user/repo] x"},
		{"user", "[user/repo] x", "[repo] x"},
		{"user", "[user2/repo] x", "[user2/repo] x"},
		{"user", "[user] x", "[user] x"},
	}
	for _, tt := range tests {
		if got := shortenRepo(tt.owner, tt.message); got != tt.want {
			t.Errorf("shortenRepo(%q, %q) = %q, want %q", tt.owner, tt.message, got, tt.want)
		}
	}
}
