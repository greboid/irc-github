package main

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	mirrorMarkerRe = regexp.MustCompile(`\A<!-- emberrelay number=(\d+) `)
	itemURLRe      = regexp.MustCompile(`/(issues|pulls)/\d+$`)
)

func (w *webhook) useMirroredNumbers(rules []rewriteRule) {
	w.Issue.HtmlURL, _ = mirroredLink(rules, w.Issue.HtmlURL, w.Issue.Body)
	w.PullRequest.HtmlURL, w.PullRequest.mirroredNumber = mirroredLink(rules, w.PullRequest.HtmlURL, w.PullRequest.Body)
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
