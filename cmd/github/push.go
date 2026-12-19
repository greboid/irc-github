package main

import (
	"fmt"
	"strings"
)

type githubPushHandler struct{}

func isZeroID(id string) bool {
	return id != "" && strings.Trim(id, "0") == ""
}

// isCreatedRef covers forgejo, which has no created flag.
func (w *webhook) isCreatedRef() bool {
	return w.Created || isZeroID(w.Before)
}

// isDeletedRef covers forgejo, which has no deleted flag.
func (w *webhook) isDeletedRef() bool {
	return w.Deleted || isZeroID(w.After)
}

func (w *webhook) commitCount() int {
	return max(len(w.Commits), w.TotalCommits)
}

// isForcedPush covers forgejo, which has no forced flag: there an update that
// adds no commits can only be a branch being moved backwards.
func (w *webhook) isForcedPush() bool {
	return w.Forced || (w.CompareURL != "" && w.commitCount() == 0 && !w.isCreatedRef() && !w.isDeletedRef())
}

// newCommits returns the commits to announce and how many the payload left out.
func (w *webhook) newCommits() ([]Commit, int) {
	if w.CompareURL != "" && w.isCreatedRef() {
		// Forgejo lists the latest commits in the history of a new ref, whether
		// or not they are new, so only the head commit is meaningful.
		if w.HeadCommit == nil {
			return nil, 0
		}
		return []Commit{*w.HeadCommit}, 0
	}
	return w.Commits, w.commitCount() - len(w.Commits)
}

func (g *githubPushHandler) handlePushEvent(data webhook) (messages []string) {
	if data.isDeletedRef() {
		return g.handleDelete(data)
	} else if data.isCreatedRef() {
		return g.handleCreate(data)
	} else {
		return g.handleCommit(data)
	}
}

func (g *githubPushHandler) handleDelete(data webhook) (messages []string) {
	return []string{fmt.Sprintf(
		"[%s] %s deleted %s",
		data.Repository.FullName,
		data.Sender.Login,
		parseRef(data.Refspec, data.RefType),
	)}
}

func (g *githubPushHandler) handleCreate(data webhook) (messages []string) {
	actor := data.Pusher.displayName()
	message := fmt.Sprintf("[%s] %s created %s", data.Repository.FullName, actor, parseRef(data.Refspec, ""))
	if data.Baserefspec != "" {
		message += fmt.Sprintf(" from %s", parseRef(data.Baserefspec, ""))
	}
	commits, omitted := data.newCommits()
	link := data.compareLink()
	if len(commits) == 1 && omitted == 0 {
		if link == "" {
			link = commits[0].URL
		}
		message += fmt.Sprintf(": %s %s", shortID(commits[0].ID), commits[0].describe(actor))
		return []string{withLink(message, link)}
	}
	if len(commits) > 0 {
		message += fmt.Sprintf(" with %d commits", len(commits)+omitted)
	}
	return append([]string{withLink(message, link)}, commitLines(commits, omitted, actor)...)
}

func (g *githubPushHandler) handleCommit(data webhook) (messages []string) {
	actor := data.Pusher.displayName()
	repo := data.Repository.FullName
	ref := parseRef(data.Refspec, "")
	count := data.commitCount()
	verb := "pushed"
	if data.isForcedPush() {
		verb = "force-pushed"
	}
	if count == 0 {
		if !data.isForcedPush() {
			return nil
		}
		return []string{withLink(
			fmt.Sprintf("[%s] %s %s %s to %s", repo, actor, verb, ref, shortID(data.After)),
			data.compareLink(),
		)}
	}
	if count == 1 && len(data.Commits) == 1 {
		commit := data.Commits[0]
		link := commit.URL
		if link == "" || data.isForcedPush() {
			link = data.compareLink()
		}
		return []string{withLink(
			fmt.Sprintf("[%s] %s %s %s to %s: %s", repo, actor, verb, shortID(commit.ID), ref.target(), commit.describe(actor)),
			link,
		)}
	}
	header := withLink(
		fmt.Sprintf("[%s] %s %s %d commits to %s", repo, actor, verb, count, ref.target()),
		data.compareLink(),
	)
	return append([]string{header}, commitLines(data.Commits, count-len(data.Commits), actor)...)
}
