package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
)

type messageSender interface {
	SendChannelMessage(channel string, messages ...string) error
}

type githubWebhookHandler struct {
	sender         messageSender
	hookSender     string
	ignoredSenders []string
	rewriteRules   []rewriteRule
	// batcher is nil when events are announced immediately.
	batcher *eventBatcher
}

var githubEventHandlers = map[string]func(webhook) []string{
	"ping":          handleGithubPing,
	"push":          (&githubPushHandler{}).handlePushEvent,
	"pull_request":  (&githubPRHandler{}).handlePREvent,
	"issues":        (&githubissuehandler{}).handleIssueEvent,
	"issue_comment": (&githubIssueCommenthandler{}).handleIssueCommentEvent,
	"check_run":     (&githubCheckRunHandler{}).handleCheckRunEvent,
	"check_suite":   (&githubCheckSuiteHandler{}).handleCheckSuiteEvent,
	"status":        (&githubStatusHandler{}).handleStatusEvent,
	"release":       (&githubReleaseHandler{}).handleReleaseEvent,
	"create":        (&githubCreateHandler{}).handleCreateEvent,
	"delete":        handleDeleteEvent,
	"package":       (&githubPackageHandler{}).handlePackageEvent,
}

func handleGithubPing(data webhook) []string {
	return []string{fmt.Sprintf("Ping received for %s", data.Repository.FullName)}
}

func (g *githubWebhookHandler) handleWebhook(eventType string, bodyBytes []byte) error {
	return g.handleEvent("github", githubEventHandlers, eventType, bodyBytes)
}

func (g *githubWebhookHandler) handleEvent(source string, handlers map[string]func(webhook) []string, eventType string, bodyBytes []byte) error {
	handler, ok := handlers[eventType]
	if !ok {
		return nil
	}
	data := webhook{}
	if err := json.Unmarshal(bodyBytes, &data); err != nil {
		return fmt.Errorf("parsing %s event: %w", eventType, err)
	}
	if source == "forgejo" {
		data.useMirroredUsers()
	}
	g.hookSender = data.senderLogin()
	if slices.Contains(g.ignoredSenders, g.hookSender) {
		return nil
	}
	data.useMirroredNumbers(g.rewriteRules)
	e := event{kind: eventType, data: data, handler: handler}
	if g.batcher != nil {
		g.batcher.add(batchKey{source: source, repo: data.repo().FullName, private: data.repo().IsPrivate}, e)
		return nil
	}
	if err := g.sendMessage(data.repo().IsPrivate, combineEvents([]event{e})...); err != nil {
		slog.Error("Error handling event", slog.String("source", source), slog.String("event", eventType), slog.Any("error", err))
	}
	return nil
}

func (g *githubWebhookHandler) sendMessage(isPrivate bool, messages ...string) error {
	if len(messages) == 0 || slices.Contains(g.ignoredSenders, g.hookSender) {
		return nil
	}
	notifyChannel := *Channel
	if isPrivate && *HidePrivate {
		return nil
	}
	if isPrivate && len(*PrivateChannel) != 0 {
		notifyChannel = *PrivateChannel
	}
	for i := range messages {
		messages[i] = rewriteMessage(g.rewriteRules, shortenRepo(*DefaultOwner, messages[i]))
	}
	return g.sender.SendChannelMessage(notifyChannel, messages...)
}

// shortenRepo removes the default owner from a message's leading [owner/repo].
func shortenRepo(owner string, message string) string {
	if owner == "" {
		return message
	}
	if after, ok := strings.CutPrefix(message, "["+owner+"/"); ok {
		return "[" + after
	}
	return message
}

func rewriteMessage(rules []rewriteRule, message string) string {
	for _, rule := range rules {
		message = strings.ReplaceAll(message, rule.from, rule.to)
	}
	return message
}
