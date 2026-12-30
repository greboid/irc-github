package main

import "strings"

// hook data
type webhook struct {
	Action       string      `json:"action"`
	Before       string      `json:"before"`
	After        string      `json:"after"`
	HeadCommit   *Commit     `json:"head_commit"`
	TotalCommits int         `json:"total_commits"`
	Repository   Repository  `json:"repository"`
	PullRequest  PullRequest `json:"pull_request"`
	Sender       Sender      `json:"sender"`
	Refspec      string      `json:"ref"`
	RefType      string      `json:"ref_type"`
	Pusher       Pusher      `json:"pusher"`
	Forced       bool        `json:"forced"`
	Deleted      bool        `json:"deleted"`
	Created      bool        `json:"created"`
	CompareLink  string      `json:"compare"`
	CompareURL   string      `json:"compare_url"`
	Commits      []Commit    `json:"commits"`
	Baserefspec  string      `json:"base_ref"`
	Issue        Issue       `json:"issue"`
	Comment      Comment     `json:"comment"`
	Release      Release     `json:"release"`
	CheckRun     CheckRun    `json:"check_run"`
	CheckSuite   CheckSuite  `json:"check_suite"`
	Package      *Package    `json:"package"`
	State        string      `json:"state"`
	Context      string      `json:"context"`
	TargetURL    string      `json:"target_url"`
	Run          WorkflowRun `json:"run"`
	Job          WorkflowJob `json:"job"`
}

// compareLink covers github's "compare" and forgejo's "compare_url".
func (w *webhook) compareLink() string {
	if w.CompareLink != "" {
		return w.CompareLink
	}
	// Forgejo sends its base URL, or a comparison with the zero commit, when
	// there is nothing to compare with.
	_, comparison, ok := strings.Cut(w.CompareURL, "/compare/")
	if !ok || strings.HasPrefix(comparison, "0000000") {
		return ""
	}
	return w.CompareURL
}

// repo covers forgejo workflow payloads, which nest the repository in run.
func (w *webhook) repo() Repository {
	if w.Repository.FullName != "" {
		return w.Repository
	}
	return w.Run.Repository
}

// senderLogin covers forgejo workflow payloads, which have no sender.
func (w *webhook) senderLogin() string {
	if w.Sender.Login != "" {
		return w.Sender.Login
	}
	return w.Run.TriggerUser.Login
}

type Repository struct {
	FullName  string `json:"full_name"`
	HtmlURL   string `json:"html_url"`
	IsPrivate bool   `json:"private"`
}

type Commit struct {
	ID        string `json:"id"`
	Message   string `json:"message"`
	URL       string `json:"url"`
	Author    Author `json:"author"`
	Committer Author `json:"committer"`
}

type PullRequest struct {
	Number         int               `json:"number"`
	Commits        int               `json:"commits"`
	Head           PullRequestBranch `json:"head"`
	Base           PullRequestBranch `json:"base"`
	MergeCommitSha string            `json:"merge_commit_sha"`
	HtmlURL        string            `json:"html_url"`
	Url            string            `json:"url"`
	State          string            `json:"state"`
	Title          string            `json:"title"`
	Body           string            `json:"body"`
	User           User              `json:"user"`
	MergedAt       string            `json:"merged_at"`
	Merged         bool              `json:"merged"`
	MergedBy       User              `json:"merged_by"`
	Sender         Sender            `json:"sender"`
	mirroredNumber int
}

func (p PullRequest) displayNumber() int {
	if p.mirroredNumber != 0 {
		return p.mirroredNumber
	}
	return p.Number
}

type PullRequestBranch struct {
	Ref  string      `json:"ref"`
	Repo *Repository `json:"repo"`
}

// isMerged covers github's merged_at timestamp and forgejo's merged flag.
func (p PullRequest) isMerged() bool {
	return p.MergedAt != "" || p.Merged
}

type Comment struct {
	Body string `json:"body"`
}

type Issue struct {
	Body    string `json:"body"`
	HtmlURL string `json:"html_url"`
	Title   string `json:"title"`
	State   string `json:"state"`
	User    User   `json:"user"`
}

type Release struct {
	HtmlURL    string `json:"html_url"`
	TagName    string `json:"tag_name"`
	Name       string `json:"name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Author     User   `json:"author"`
}

type CheckRun struct {
	HeadSha    string     `json:"head_sha"`
	App        App        `json:"app"`
	CheckSuite CheckSuite `json:"check_suite"`
	Name       string     `json:"name"`
	Status     string     `json:"status"`
	Conclusion string     `json:"conclusion"`
	HtmlURL    string     `json:"html_url"`
}

type CheckSuite struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	HeadBranch string `json:"head_branch"`
	App        App    `json:"app"`
}

type App struct {
	Name string `json:"name"`
}

type WorkflowRun struct {
	ID          int64      `json:"id"`
	WorkflowID  string     `json:"workflow_id"`
	PrettyRef   string     `json:"prettyref"`
	Status      string     `json:"status"`
	HtmlURL     string     `json:"html_url"`
	Repository  Repository `json:"repository"`
	TriggerUser User       `json:"trigger_user"`
}

type WorkflowJob struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	HtmlURL string `json:"html_url"`
}

type Pusher struct {
	Name  string `json:"name"`
	Login string `json:"login"`
}

// displayName covers github's pusher.name and forgejo's pusher.login.
func (p Pusher) displayName() string {
	if p.Name != "" {
		return p.Name
	}
	return p.Login
}

type Author struct {
	User string `json:"username"`
	Name string `json:"name"`
}

// authorDisplayName covers forgejo automerge commits where the git author
// email matches no forgejo user and username is empty.
func (c Commit) authorDisplayName() string {
	if c.Author.User != "" {
		return c.Author.User
	}
	return c.Author.Name
}

type Sender struct {
	Login string `json:"login"`
}

type User struct {
	Login string `json:"login"`
}
