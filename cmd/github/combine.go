package main

import (
	"fmt"
	"strings"
)

type event struct {
	kind    string
	data    webhook
	handler func(webhook) []string
}

// batch holds the events received for one repository in a short period. Each
// pass merges related events; whatever is left is announced individually.
type batch struct {
	events []event
	used   []bool
	output [][]string
}

func combineEvents(events []event) (messages []string) {
	b := &batch{
		events: events,
		used:   make([]bool, len(events)),
		output: make([][]string, len(events)),
	}
	b.combinePullRequests()
	b.combineReleases()
	b.combineRefs()
	b.combineCheckSuites()
	b.combineWorkflows()
	b.combinePackages()
	for i, e := range b.events {
		if !b.used[i] {
			b.output[i] = e.handler(e.data)
		}
		messages = append(messages, b.output[i]...)
	}
	return messages
}

// find returns the indexes of unused events that match.
func (b *batch) find(match func(kind string, data *webhook) bool) (found []int) {
	for i := range b.events {
		if !b.used[i] && match(b.events[i].kind, &b.events[i].data) {
			found = append(found, i)
		}
	}
	return found
}

// take marks matching events as announced and returns them.
func (b *batch) take(match func(kind string, data *webhook) bool) (taken []webhook) {
	for _, i := range b.find(match) {
		b.used[i] = true
		taken = append(taken, b.events[i].data)
	}
	return taken
}

func isRefCreation(kind string, data *webhook, ref gitRef, actor string) bool {
	return (kind == "create" || (kind == "push" && data.isCreatedRef() && !data.isDeletedRef())) &&
		parseRef(data.Refspec, data.RefType) == ref && data.Sender.Login == actor
}

func isRefDeletion(kind string, data *webhook, ref gitRef, actor string) bool {
	return (kind == "delete" || (kind == "push" && data.isDeletedRef())) &&
		parseRef(data.Refspec, data.RefType) == ref && data.Sender.Login == actor
}

func (b *batch) combinePullRequests() {
	for i := range b.events {
		data := b.events[i].data
		if b.used[i] || b.events[i].kind != "pull_request" {
			continue
		}
		pr := data.PullRequest
		actor := data.Sender.Login
		head := gitRef{kind: "branch", name: pr.Head.Ref}
		base := gitRef{kind: "branch", name: pr.Base.Ref}
		// A fork's branch can share its name with an unrelated one in this repository.
		sameRepo := pr.Head.Repo != nil && pr.Head.Repo.FullName == data.Repository.FullName
		context := prContext{}
		switch data.Action {
		case "opened":
			if !sameRepo {
				break
			}
			related := b.take(func(kind string, other *webhook) bool {
				return isRefCreation(kind, other, head, actor) ||
					(kind == "push" && parseRef(other.Refspec, "") == head && other.Sender.Login == actor &&
						!other.isDeletedRef() && !other.isForcedPush())
			})
			for _, push := range related {
				commits, omitted := push.newCommits()
				context.commits = append(context.commits, commits...)
				context.omitted += omitted
			}
		case "closed":
			if pr.isMerged() && pr.MergeCommitSha != "" {
				pushes := b.take(func(kind string, other *webhook) bool {
					return kind == "push" && parseRef(other.Refspec, "") == base &&
						other.After == pr.MergeCommitSha && !other.isForcedPush()
				})
				// Commits from this repository were announced when their branch was pushed.
				if !sameRepo {
					for _, push := range pushes {
						commits, omitted := push.newCommits()
						context.commits = append(context.commits, commits...)
						context.omitted += omitted
					}
				}
			}
			if sameRepo {
				context.branchDeleted = len(b.take(func(kind string, other *webhook) bool {
					return isRefDeletion(kind, other, head, actor)
				})) > 0
			}
		default:
			continue
		}
		b.used[i] = true
		b.output[i] = (&githubPRHandler{}).handlePRWithContext(data, context)
	}
}

func (b *batch) combineReleases() {
	handler := &githubReleaseHandler{}
	for i := range b.events {
		data := b.events[i].data
		if b.used[i] || b.events[i].kind != "release" || !handler.isAnnounced(data) {
			continue
		}
		actor := data.Sender.Login
		related := b.take(func(kind string, other *webhook) bool {
			return kind == "release" && handler.isAnnounced(*other) &&
				other.Release.TagName == data.Release.TagName && other.Sender.Login == actor
		})
		// Publishing a release supersedes creating it.
		announced := related[0]
		for _, other := range related {
			if other.Action != "created" || announced.Action == "created" {
				announced = other
			}
		}
		tag := gitRef{kind: "tag", name: data.Release.TagName}
		tags := b.take(func(kind string, other *webhook) bool {
			return isRefCreation(kind, other, tag, actor)
		})
		from := ""
		for _, other := range tags {
			if other.Baserefspec != "" {
				from = parseRef(other.Baserefspec, "").String()
			}
		}
		b.output[i] = handler.handleReleaseWithTag(announced, len(tags) > 0, from)
	}
}

// combineRefs drops the create and delete events that repeat a push event.
func (b *batch) combineRefs() {
	for i := range b.events {
		data := b.events[i].data
		if b.used[i] || b.events[i].kind != "push" {
			continue
		}
		ref := parseRef(data.Refspec, "")
		actor := data.Sender.Login
		b.take(func(kind string, other *webhook) bool {
			return (data.isCreatedRef() && kind == "create" && isRefCreation(kind, other, ref, actor)) ||
				(data.isDeletedRef() && kind == "delete" && isRefDeletion(kind, other, ref, actor))
		})
	}
}

type failure struct {
	name       string
	conclusion string
	url        string
}

// failureMessage only states an individual conclusion if it differs from the overall one.
func failureMessage(subject string, overall string, failures []failure, groupURL string) []string {
	if overall == "" {
		overall = failures[0].conclusion
		for _, f := range failures {
			if f.conclusion == "failed" {
				overall = f.conclusion
			}
		}
	}
	var items []string
	for _, f := range failures {
		item := f.name
		if f.conclusion != overall {
			item += " " + f.conclusion
		}
		items = appendUnique(items, item)
	}
	url := groupURL
	if len(failures) == 1 || url == "" {
		url = failures[0].url
	}
	return listMessage(subject+" "+overall, items, url)
}

func (b *batch) combineCheckSuites() {
	isFailedRun := func(kind string, data *webhook) bool {
		return kind == "check_run" && data.Action == "completed" && actionableConclusion(data.CheckRun.Conclusion) != ""
	}
	for i := range b.events {
		data := b.events[i].data
		if b.used[i] || !isFailedRun(b.events[i].kind, &data) || data.CheckRun.CheckSuite.ID == 0 {
			continue
		}
		suite := data.CheckRun.CheckSuite
		isSibling := func(kind string, other *webhook) bool {
			return isFailedRun(kind, other) && other.CheckRun.CheckSuite.ID == suite.ID
		}
		suites := b.take(func(kind string, other *webhook) bool {
			return kind == "check_suite" && other.Action == "completed" && other.CheckSuite.ID == suite.ID &&
				actionableConclusion(other.CheckSuite.Conclusion) != ""
		})
		if len(suites) == 0 && len(b.find(isSibling)) == 1 {
			continue
		}
		app, noun, overall := data.CheckRun.App.Name, "checks", ""
		if len(suites) > 0 {
			suite = suites[len(suites)-1].CheckSuite
			app, noun, overall = suite.App.Name, "check suite", actionableConclusion(suite.Conclusion)
		}
		subject := fmt.Sprintf("[%s] %s %s", data.Repository.FullName, app, noun)
		if suite.HeadBranch != "" {
			subject += " on branch " + suite.HeadBranch
		}
		var failures []failure
		for _, run := range b.take(isSibling) {
			failures = append(failures, failure{
				name:       run.CheckRun.Name,
				conclusion: actionableConclusion(run.CheckRun.Conclusion),
				url:        run.CheckRun.HtmlURL,
			})
		}
		url := ""
		if data.Repository.HtmlURL != "" && data.CheckRun.HeadSha != "" {
			url = fmt.Sprintf("%s/commit/%s/checks", data.Repository.HtmlURL, data.CheckRun.HeadSha)
		}
		b.output[i] = failureMessage(subject, overall, failures, url)
	}
}

func (b *batch) combineWorkflows() {
	isFailedJob := func(kind string, data *webhook) bool {
		return strings.HasPrefix(kind, "workflow_job_") && actionableConclusion(data.Job.Status) != ""
	}
	for i := range b.events {
		data := b.events[i].data
		if b.used[i] || !isFailedJob(b.events[i].kind, &data) || data.Run.ID == 0 {
			continue
		}
		isSibling := func(kind string, other *webhook) bool {
			return isFailedJob(kind, other) && other.Run.ID == data.Run.ID
		}
		runs := b.take(func(kind string, other *webhook) bool {
			return strings.HasPrefix(kind, "workflow_run_") && other.Run.ID == data.Run.ID &&
				actionableConclusion(other.Run.Status) != ""
		})
		if len(runs) == 0 && len(b.find(isSibling)) == 1 {
			continue
		}
		overall := ""
		if len(runs) > 0 {
			overall = actionableConclusion(runs[len(runs)-1].Run.Status)
		}
		var failures []failure
		for _, job := range b.take(isSibling) {
			failures = append(failures, failure{
				name:       job.Job.Name,
				conclusion: actionableConclusion(job.Job.Status),
				url:        job.Job.HtmlURL,
			})
		}
		subject := fmt.Sprintf("[%s] workflow %s on %s", data.repo().FullName, data.Run.WorkflowID, data.Run.PrettyRef)
		b.output[i] = failureMessage(subject, overall, failures, data.Run.HtmlURL)
	}
}

func (b *batch) combinePackages() {
	for i := range b.events {
		data := b.events[i].data
		if b.used[i] || b.events[i].kind != "package" || data.Package == nil || data.packageAction() == "" {
			continue
		}
		related := b.take(func(kind string, other *webhook) bool {
			return kind == "package" && other.Package != nil &&
				other.packageAction() == data.packageAction() &&
				other.packageOrigin() == data.packageOrigin() &&
				other.packageActor() == data.packageActor() &&
				other.Package.packageType() == data.Package.packageType() &&
				other.Package.Name == data.Package.Name
		})
		b.output[i] = packageMessage(related)
	}
}
