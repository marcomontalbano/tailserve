// Package dashboard renders the page that links to every reachable Service.
package dashboard

import (
	"cmp"
	_ "embed"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/marcomontalbano/tailserve/internal/status"
)

//go:embed dashboard.html
var pageSource string

var page = template.Must(template.New("dashboard").Funcs(template.FuncMap{"withCode": withCode}).Parse(pageSource))

// localOnlyGroupName titles the group of Services whose Repository has no remote, or that run outside any Repository.
const localOnlyGroupName = "Local only"

// pageData is what the Dashboard template renders.
type pageData struct {
	// TailscaleProblem says why Tailscale is not connected, such as "Tailscale is disconnected. Connect …"; empty when it is.
	TailscaleProblem string
	Groups           []group
}

// group is the Services of one Repository owner, such as "marcomontalbano", or of localOnlyGroupName.
type group struct {
	Name  string
	Links []link
}

// link is one Service on the Dashboard.
type link struct {
	Port uint16
	// Name is the Repository name, else the folder name, else the Docker container, else "<tool> on <port>".
	Name string
	// Location is the path inside the Repository, "/ (repo root)" at its root, or the folder outside any Repository.
	Location string
	// Tool is what the Service runs, such as "astro dev", or its Process name.
	Tool string
	// Folder is the full working folder with "~" for the home folder, which orders the links; empty when unknown.
	Folder string
	// URL opens the Service; empty for a Service that is not on the tailnet, on the tailnet Dashboard.
	URL string
	// RepositoryURL is the web page of the Repository; empty when it has no remote.
	RepositoryURL string
	// RepositoryHost is the host of RepositoryURL, such as "github.com", for the button's label.
	RepositoryHost string
	// RepositoryFullName is "<owner>/<name>" of the Repository, for the button's label.
	RepositoryFullName string
	// IsOutsideTailserve marks a Service that someone else made reachable.
	IsOutsideTailserve bool
	// NotServedReason says why tailserve could not put this allowed Service on the tailnet;
	// empty when it is served, or when the Tailscale problem notice already explains it.
	NotServedReason string

	// groupName is the group the link belongs to.
	groupName string
}

// Handler serves the Dashboard for the Snapshot that currentSnapshot returns at each request.
// When isOnThisMachine, the page links each Service at localhost instead of its tailnet address.
func Handler(currentSnapshot func() status.Snapshot, isOnThisMachine bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/" {
			http.NotFound(w, request)
			return
		}
		snapshot := currentSnapshot()
		links := dashboardLinks(snapshot.Rows, isOnThisMachine, snapshot.TailscaleError != "")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = page.Execute(w, pageData{TailscaleProblem: snapshot.TailscaleError, Groups: groupByOwner(links)})
	})
}

// dashboardLinks lists the Served Services of rows, and the allowed ones that are
// NotServed, sorted by folder and then port so the Services of one Repository sit
// together. When isOnThisMachine, each link opens the Service at localhost instead
// of its tailnet address, which works even for a NotServed one. hasTailscaleProblem
// leaves out the reason of NotServed links, since the page explains it once.
func dashboardLinks(rows []status.Row, isOnThisMachine, hasTailscaleProblem bool) []link {
	var links []link
	for _, row := range rows {
		if row.State != status.Served && row.State != status.ServedOutsideTailserve && row.State != status.NotServed {
			continue
		}
		service := row.Service
		serviceLink := link{
			Port:               service.Port,
			Name:               cmp.Or(service.FolderName(), service.Container, fmt.Sprintf("%s on %d", service.ToolName(), service.Port)),
			Location:           service.ShortFolder(),
			Tool:               service.ToolName(),
			Folder:             service.ShortFolder(),
			URL:                row.Detail,
			IsOutsideTailserve: row.State == status.ServedOutsideTailserve,
			groupName:          localOnlyGroupName,
		}
		if row.State == status.NotServed {
			serviceLink.URL = ""
			if !hasTailscaleProblem {
				serviceLink.NotServedReason = row.Detail
			}
		}
		if isOnThisMachine {
			serviceLink.URL = fmt.Sprintf("http://localhost:%d/", service.Port)
		}
		if repository := service.Repository; repository != nil {
			serviceLink.Name = repository.Name
			serviceLink.Location = cmp.Or(service.PathInRepository(), "/ (repo root)")
			if repository.WebURL != "" {
				serviceLink.groupName = repository.Owner
				serviceLink.RepositoryURL = repository.WebURL
				serviceLink.RepositoryFullName = repository.Owner + "/" + repository.Name
				if repositoryURL, err := url.Parse(repository.WebURL); err == nil {
					serviceLink.RepositoryHost = repositoryURL.Host
				}
			}
		}
		links = append(links, serviceLink)
	}

	slices.SortFunc(links, func(a, b link) int {
		// Services with an unknown folder go last.
		if (a.Folder == "") != (b.Folder == "") {
			if a.Folder == "" {
				return 1
			}
			return -1
		}
		return cmp.Or(
			cmp.Compare(a.Folder, b.Folder),
			cmp.Compare(a.Port, b.Port),
		)
	})
	return links
}

// groupByOwner splits links by Repository owner, sorted by name, with the local only group last.
func groupByOwner(links []link) []group {
	var groups []group
	for _, serviceLink := range links {
		index := slices.IndexFunc(groups, func(existing group) bool { return existing.Name == serviceLink.groupName })
		if index < 0 {
			groups = append(groups, group{Name: serviceLink.groupName})
			index = len(groups) - 1
		}
		groups[index].Links = append(groups[index].Links, serviceLink)
	}
	slices.SortFunc(groups, func(a, b group) int {
		if (a.Name == localOnlyGroupName) != (b.Name == localOnlyGroupName) {
			if a.Name == localOnlyGroupName {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return groups
}

// withCode escapes text for the page, turning each `quoted` part into a <code>
// element, as tailserve's messages quote the commands to run.
func withCode(text string) template.HTML {
	parts := strings.Split(text, "`")
	var html strings.Builder
	for index, part := range parts {
		escaped := template.HTMLEscapeString(part)
		switch {
		case index%2 == 0:
			html.WriteString(escaped)
		case index == len(parts)-1:
			// A backtick without its closing one stays as it is.
			html.WriteString("`" + escaped)
		default:
			html.WriteString("<code>" + escaped + "</code>")
		}
	}
	return template.HTML(html.String())
}
