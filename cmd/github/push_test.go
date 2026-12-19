package main

import (
	"github.com/sebdah/goldie/v2"
	"reflect"
	"strings"
	"testing"
)

func Test_parseRef(t *testing.T) {
	tests := []struct {
		refspec string
		refType string
		want    string
	}{
		{refspec: "refs/heads/master", want: "branch master"},
		{refspec: "refs/heads/feature/x", refType: "branch", want: "branch feature/x"},
		{refspec: "refs/tags/v1.0.0", want: "tag v1.0.0"},
		{refspec: "v1.0.0", refType: "tag", want: "tag v1.0.0"},
		{refspec: "unknown", want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.refspec, func(t *testing.T) {
			if got := parseRef(tt.refspec, tt.refType).String(); got != tt.want {
				t.Errorf("parseRef() = %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_github_handlePushEvent(t *testing.T) {
	tests := []string{"push/basic.json", "push/tag.json", "push/branch.json"}
	gold := goldie.New(t)
	for index := range tests {
		t.Run(tests[index], func(t *testing.T) {
			g := &githubPushHandler{}
			hook := webhook{}
			err := getTestData(tests[index], &hook)
			if err != nil {
				t.Fatal("Unable to parse example data")
			}
			got := []byte(strings.Join(g.handlePushEvent(hook), "\n"))
			gold.Assert(t, tests[index], got)
		})
	}
}

func Test_github_handleCommit(t *testing.T) {
	tests := []string{"push/commit/basic.json", "push/commit/multiline_commit_message.json", "push/commit/external_merge.json"}
	gold := goldie.New(t)
	for index := range tests {
		t.Run(tests[index], func(t *testing.T) {
			g := &githubPushHandler{}
			hook := webhook{}
			err := getTestData(tests[index], &hook)
			if err != nil {
				t.Fatal("Unable to parse example data")
			}
			got := []byte(strings.Join(g.handlePushEvent(hook), "\n"))
			gold.Assert(t, tests[index], got)
		})
	}
}

func Test_githubPushHandler_handleDelete(t *testing.T) {
	tests := []string{"push/delete/delete_1.json"}
	gold := goldie.New(t)
	for index := range tests {
		t.Run(tests[index], func(t *testing.T) {
			g := &githubPushHandler{}
			hook := webhook{}
			err := getTestData(tests[index], &hook)
			if err != nil {
				t.Fatal("Unable to parse example data")
			}
			got := []byte(strings.Join(g.handleDelete(hook), "\n"))
			gold.Assert(t, tests[index], got)
		})
	}
}

func Test_github_handleCommit_authorDisplayName(t *testing.T) {
	tests := []struct {
		name   string
		commit Commit
		want   string
	}{
		{
			name:   "github username",
			commit: Commit{Author: Author{User: "testuser", Name: "Test User"}},
			want:   "testuser",
		},
		{
			name:   "forgejo automerge with no matching user",
			commit: Commit{Author: Author{User: "", Name: "Auto Updater"}},
			want:   "Auto Updater",
		},
		{
			name:   "both empty",
			commit: Commit{Author: Author{User: "", Name: ""}},
			want:   "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.commit.authorDisplayName(); got != tt.want {
				t.Errorf("authorDisplayName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_github_handleCommit_shortID(t *testing.T) {
	g := &githubPushHandler{}
	got := g.handleCommit(webhook{
		Repository: Repository{FullName: "user/repo"},
		Commits: []Commit{
			{ID: "abc", Message: "short id\nsecond line"},
		},
	})
	want := []string{"[user/repo]  pushed abc to : short id"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("handleCommit() = %v, want %v", got, want)
	}
}
