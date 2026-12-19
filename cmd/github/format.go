package main

import (
	"fmt"
	"slices"
	"strings"
)

// IRC lines are limited to 512 bytes including the sender prefix and channel.
const maxLineLength = 400

type gitRef struct {
	kind string
	name string
}

// parseRef accepts full refs (refs/heads/x) and bare names with a separate type.
func parseRef(refspec string, refType string) gitRef {
	if after, ok := strings.CutPrefix(refspec, "refs/heads/"); ok {
		return gitRef{kind: "branch", name: after}
	}
	if after, ok := strings.CutPrefix(refspec, "refs/tags/"); ok {
		return gitRef{kind: "tag", name: after}
	}
	return gitRef{kind: refType, name: refspec}
}

func (r gitRef) String() string {
	if r.kind == "" {
		return r.name
	}
	return r.kind + " " + r.name
}

// target omits the word "branch", for use where a branch is the usual case.
func (r gitRef) target() string {
	if r.kind == "branch" {
		return r.name
	}
	return r.String()
}

func shortID(id string) string {
	return id[:min(len(id), 7)]
}

func (c Commit) subject() string {
	subject, _, _ := strings.Cut(c.Message, "\n")
	return strings.TrimSpace(subject)
}

// describe names the author only when it isn't the person already named in the message.
func (c Commit) describe(actor string) string {
	description := c.subject()
	if author := c.authorDisplayName(); author != "" && author != actor {
		description += fmt.Sprintf(" (%s)", author)
	}
	return description
}

func commitLines(commits []Commit, omitted int, actor string) []string {
	items := make([]string, 0, len(commits)+1)
	for _, commit := range commits {
		items = append(items, shortID(commit.ID)+" "+commit.describe(actor))
	}
	if omitted > 0 {
		items = append(items, fmt.Sprintf("and %d more", omitted))
	}
	return wrapItems(items, " | ")
}

// wrapItems joins items into as few lines as possible, never splitting an item.
func wrapItems(items []string, separator string) (lines []string) {
	const indent = "  "
	line := ""
	for _, item := range items {
		switch {
		case line == "":
			line = indent + item
		case len(line)+len(separator)+len(item) > maxLineLength:
			lines = append(lines, line)
			line = indent + item
		default:
			line += separator + item
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// listMessage puts the items on the same line as the header if they fit.
func listMessage(header string, items []string, url string) []string {
	message := withLink(header+": "+strings.Join(items, ", "), url)
	if len(message) <= maxLineLength {
		return []string{message}
	}
	return append([]string{withLink(header, url)}, wrapItems(items, ", ")...)
}

func withLink(message string, url string) string {
	if url == "" {
		return message
	}
	return message + " - " + url
}

func appendUnique(items []string, item string) []string {
	if slices.Contains(items, item) {
		return items
	}
	return append(items, item)
}
