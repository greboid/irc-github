package main

import (
	"fmt"
	"strings"
)

type githubPRHandler struct{}

// prContext is what other events in the same batch add to a pull request event.
type prContext struct {
	commits       []Commit
	omitted       int
	branchDeleted bool
}

func (g *githubPRHandler) handlePREvent(data webhook) (messages []string) {
	return g.handlePRWithContext(data, prContext{})
}

func (g *githubPRHandler) handlePRWithContext(data webhook, context prContext) (messages []string) {
	pr := data.PullRequest
	author := pr.User.Login
	var actor, action, suffix string
	switch {
	case data.Action == "opened":
		actor, action = author, "opened"
		if pr.Commits == 1 {
			suffix = " (1 commit)"
		} else if pr.Commits > 1 {
			suffix = fmt.Sprintf(" (%d commits)", pr.Commits)
		}
	case data.Action == "closed" && pr.isMerged():
		actor, action = pr.MergedBy.Login, "merged"
	case data.Action == "closed":
		actor, action = data.Sender.Login, "closed"
	default:
		return nil
	}
	message := fmt.Sprintf("[%s] %s %s PR", data.Repository.FullName, actor, action)
	if number := pr.displayNumber(); number != 0 {
		message += fmt.Sprintf(" #%d", number)
	}
	if author != actor {
		message += " from " + author
	}
	if action == "merged" && pr.Base.Ref != "" {
		message += " into " + pr.Base.Ref
	}
	if context.branchDeleted {
		message += ", branch deleted"
	}
	message += fmt.Sprintf(": %s%s", pr.Title, suffix)
	return append(
		[]string{withLink(message, pr.HtmlURL)},
		commitLines(g.undescribedCommits(pr, context.commits), context.omitted, actor)...,
	)
}

// undescribedCommits drops commits that only repeat the pull request's title.
func (g *githubPRHandler) undescribedCommits(pr PullRequest, commits []Commit) (remaining []Commit) {
	for _, commit := range commits {
		subject := commit.subject()
		if subject == pr.Title || subject == fmt.Sprintf("%s (#%d)", pr.Title, pr.Number) {
			continue
		}
		if commit.ID == pr.MergeCommitSha && strings.HasPrefix(subject, "Merge pull request ") {
			continue
		}
		remaining = append(remaining, commit)
	}
	return remaining
}
