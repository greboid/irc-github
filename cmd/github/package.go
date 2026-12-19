package main

import (
	"fmt"
	"strings"
)

type PackageVersion struct {
	Version string `json:"version"`
}

type Package struct {
	Name           string          `json:"name"`
	Type           string          `json:"type"`
	PackageType    string          `json:"package_type"`
	Version        string          `json:"version"`
	HtmlURL        string          `json:"html_url"`
	Owner          *User           `json:"owner"`
	Creator        *User           `json:"creator"`
	PackageVersion *PackageVersion `json:"package_version"`
}

// packageType covers forgejo's "type" and github's "package_type".
func (p *Package) packageType() string {
	if p.Type != "" {
		return p.Type
	}
	return p.PackageType
}

// packageVersion covers forgejo's top-level version and github's nested
// package_version.version.
func (p *Package) packageVersion() string {
	if p.Version != "" {
		return p.Version
	}
	if p.PackageVersion != nil {
		return p.PackageVersion.Version
	}
	return ""
}

// packageOrigin covers packages uploaded to a user or org, which have no
// repository in the payload.
func (w *webhook) packageOrigin() string {
	if w.Repository.FullName == "" && w.Package.Owner != nil {
		return w.Package.Owner.Login
	}
	return w.Repository.FullName
}

func (w *webhook) packageActor() string {
	if w.Sender.Login == "" && w.Package.Creator != nil {
		return w.Package.Creator.Login
	}
	return w.Sender.Login
}

func (w *webhook) packageAction() string {
	switch w.Action {
	case "created", "published":
		return "published"
	case "deleted":
		return "deleted"
	}
	return ""
}

type githubPackageHandler struct{}

func (g *githubPackageHandler) handlePackageEvent(data webhook) (messages []string) {
	if data.Package == nil || data.packageAction() == "" {
		return
	}
	return packageMessage([]webhook{data})
}

// packageMessage announces events that differ only in the package's version.
func packageMessage(events []webhook) []string {
	data := events[0]
	header := fmt.Sprintf(
		"[%s] %s %s %s package %s",
		data.packageOrigin(),
		data.packageActor(),
		data.packageAction(),
		data.Package.packageType(),
		data.Package.Name,
	)
	var versions []string
	for _, e := range events {
		if version := e.Package.packageVersion(); version != "" {
			versions = appendUnique(versions, version)
		}
	}
	url := data.Package.HtmlURL
	if data.packageAction() == "deleted" {
		url = ""
	}
	switch len(versions) {
	case 0:
		return []string{withLink(header, url)}
	case 1:
		return []string{withLink(header+":"+versions[0], url)}
	}
	// Forgejo URLs end in the version; without it they lead to the package itself.
	url = strings.TrimSuffix(url, "/"+data.Package.packageVersion())
	return listMessage(header, versions, url)
}
