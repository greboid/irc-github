package main

import (
	"fmt"
	"strings"
)

type githubReleaseHandler struct{}

func (g *githubReleaseHandler) isAnnounced(data webhook) bool {
	switch data.Action {
	case "created", "published", "released", "prereleased":
		return true
	}
	return false
}

func (g *githubReleaseHandler) handleReleaseEvent(data webhook) (messages []string) {
	if !g.isAnnounced(data) {
		return []string{}
	}
	return g.handleReleaseWithTag(data, false, "")
}

func (g *githubReleaseHandler) releaseName(data webhook) string {
	if data.Release.Name == "" {
		return data.Release.TagName
	}
	return data.Release.Name
}

// handleReleaseWithTag also covers the creation of the release's tag, if that
// was part of the same batch.
func (g *githubReleaseHandler) handleReleaseWithTag(data webhook, tagCreated bool, tagFrom string) (messages []string) {
	action := "released"
	if data.Action == "created" {
		action = "created release"
	}
	name := g.releaseName(data)
	message := fmt.Sprintf("[%s] %s %s %s", data.Repository.FullName, data.Sender.Login, action, name)
	var notes []string
	if tagCreated && name != data.Release.TagName {
		notes = append(notes, "tag "+data.Release.TagName)
	}
	if data.Action == "prereleased" || data.Release.Prerelease {
		notes = append(notes, "pre-release")
	}
	if len(notes) > 0 {
		message += fmt.Sprintf(" (%s)", strings.Join(notes, ", "))
	}
	if tagFrom != "" {
		message += " from " + tagFrom
	}
	return []string{withLink(message, data.Release.HtmlURL)}
}
