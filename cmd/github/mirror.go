package main

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	mirrorMarkerRe = regexp.MustCompile(`\A<!-- emberrelay number=(\d+) `)
	mirrorAuthorRe = regexp.MustCompile(`\A<!-- emberrelay [^>]*?\bauthor=(\S+) `)
	mirrorCloserRe = regexp.MustCompile(`\A<!-- emberrelay [^>]*?\bstate=closed [^>]*?\bclosed-by=(\S+) `)
	itemURLRe      = regexp.MustCompile(`/(issues|pulls)/\d+$`)
)

func (w *webhook) useMirroredNumbers(rules []rewriteRule) {
	w.Issue.HtmlURL, _ = mirroredLink(rules, w.Issue.HtmlURL, w.Issue.Body)
	w.PullRequest.HtmlURL, w.PullRequest.mirroredNumber = mirroredLink(rules, w.PullRequest.HtmlURL, w.PullRequest.Body)
}

func (w *webhook) useMirroredUsers() {
	itemBody := w.Issue.Body
	if itemBody == "" {
		itemBody = w.PullRequest.Body
	}
	if author := firstGroup(mirrorAuthorRe, w.PullRequest.Body); author != "" {
		w.PullRequest.User.Login = author
	}

	actor := ""
	switch {
	case w.Comment.Body != "":
		if w.Action == "created" {
			actor = firstGroup(mirrorAuthorRe, w.Comment.Body)
		}
	case w.Action == "opened":
		actor = firstGroup(mirrorAuthorRe, itemBody)
	case w.Action == "closed" && !w.PullRequest.isMerged():
		actor = firstGroup(mirrorCloserRe, itemBody)
	}
	if actor != "" {
		w.Sender.Login = actor
	}
}

func firstGroup(re *regexp.Regexp, body string) string {
	if match := re.FindStringSubmatch(body); match != nil {
		return match[1]
	}
	return ""
}

func mirroredLink(rules []rewriteRule, url string, body string) (string, int) {
	marker := mirrorMarkerRe.FindStringSubmatch(body)
	item := itemURLRe.FindStringSubmatchIndex(url)
	if marker == nil || item == nil || !strings.HasPrefix(rewriteMessage(rules, url), "https://github.com/") {
		return url, 0
	}
	number, err := strconv.Atoi(marker[1])
	if err != nil {
		return url, 0
	}
	path := "/issues/"
	if url[item[2]:item[3]] == "pulls" {
		path = "/pull/"
	}
	return url[:item[0]] + path + marker[1], number
}
