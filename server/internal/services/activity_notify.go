package services

import (
	"context"
	"errors"
	"fmt"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

// audience is who gets a notice in-app.
type audience string

const (
	toAdmins audience = "ADMINS"
	toUser   audience = "USER"
)

// In-app links, relative to the web app.
const (
	linkRequests    = "/requests"
	linkTitles      = "/titles/"
	linkConnections = "/settings/connections"
	linkAgents      = "/activity/agents"
	linkActivity    = "/activity"
	// linkIssueQuery names the issue whose thread the Requests page opens.
	linkIssueQuery = "issue"
)

const (
	someone          = "Someone"
	someTitle        = "A title"
	someRequest      = "Your request"
	someIssueSubject = "a title"
	// someKind starts "a movie" or "a series" for a request the catalog doesn't know yet.
	someKind = "a "
)

// notice is one notification an event causes: its kind, who gets it in-app, and its text.
type notice struct {
	Kind  string
	To    audience
	User  domain.UserID // set when To is toUser
	Title string
	Body  string
	Link  string
	// Attention names the attention item a problem notice reports, so the notice resolves when it clears.
	Attention *attentionKey
	// ExternalOnly keeps the notice out of the bell: Magpie handles the problem on its own.
	ExternalOnly bool
	// About is the Title a pipeline notice is about. A user who sees only their own titles gets the notice
	// only when the Title is in their library.
	About *domain.TitleID
}

type attentionKey struct{ Kind, Ref string }

// lookup finds names and titles for notice text, inside the transaction of the publisher.
type lookup struct {
	s *ActivityService
}

var noticeBuilders = map[string]func(context.Context, lookup, domain.Message) ([]notice, error){}

// onNotice registers which notices events of one type cause.
func onNotice[T domain.Message](fn func(context.Context, lookup, T) ([]notice, error)) {
	var zero T
	noticeBuilders[zero.Type()] = func(ctx context.Context, l lookup, m domain.Message) ([]notice, error) {
		return fn(ctx, l, m.(T))
	}
}

func TitleLink(title domain.TitleID) string {
	return linkTitles + string(title)
}

// titleName is the title's name, or a fallback when the catalog doesn't know it.
func (l lookup) titleName(ctx context.Context, title domain.TitleID) (string, error) {
	t, err := l.s.catalog.Title(ctx, title)
	if errors.Is(err, apperr.ErrNotFound) {
		return someTitle, nil
	}
	return t.Name, err
}

// requestSubject names what a request asked for and the title it became, if the catalog has it yet.
// The event's kind and TMDB ID are used when the request itself can't be read.
func (l lookup) requestSubject(ctx context.Context, request domain.RequestID, kind domain.MediaKind, tmdb domain.TmdbID) (string, *domain.TitleID, error) {
	r, err := l.s.requests.Request(ctx, request)
	switch {
	case errors.Is(err, apperr.ErrNotFound):
	case err != nil:
		return "", nil, err
	default:
		kind, tmdb = r.Kind, r.Tmdb
		if r.Title != nil {
			name, err := l.titleName(ctx, *r.Title)
			return name, r.Title, err
		}
	}
	if kind == "" {
		return someRequest, nil, nil
	}
	t, err := l.s.catalog.TitleByTmdb(ctx, kind, tmdb)
	switch {
	case errors.Is(err, apperr.ErrNotFound):
		return "Your " + humanize(kind) + " request", nil, nil
	case err != nil:
		return "", nil, err
	}
	return t.Name, &t.ID, nil
}

func requestLink(title *domain.TitleID) string {
	if title == nil {
		return linkRequests
	}
	return TitleLink(*title)
}

// issueLink opens the issue's thread on the Requests page.
func issueLink(issue domain.IssueID) string {
	return linkRequests + "?" + linkIssueQuery + "=" + string(issue)
}

func (l lookup) issueTitle(ctx context.Context, issue domain.IssueID) (string, error) {
	i, err := l.s.requests.Issue(ctx, issue)
	if errors.Is(err, apperr.ErrNotFound) {
		return someIssueSubject, nil
	}
	if err != nil {
		return "", err
	}
	return l.titleName(ctx, i.Title)
}

// refTitle finds the title a download or media file belongs to.
func (l lookup) refTitle(ctx context.Context, kind domain.RefKind, ref string) (string, *domain.TitleID, error) {
	title, _, found, err := l.s.activity.Lookup(ctx, kind, ref)
	if err != nil || !found {
		return "", nil, err
	}
	name, err := l.titleName(ctx, title)
	return name, &title, err
}

func (l lookup) userName(ctx context.Context, user domain.UserID) (string, error) {
	u, err := l.s.users.User(ctx, user)
	switch {
	case errors.Is(err, apperr.ErrNotFound):
		return someone, nil
	case err != nil:
		return "", err
	case u.DisplayName != "":
		return u.DisplayName, nil
	}
	return u.Username, nil
}

// failure is an admin notice about a title found through a ref, named "<what>: <title>" when known.
func (l lookup) failure(ctx context.Context, kind string, what string, ref domain.RefKind, id string, reason string, attention *attentionKey) ([]notice, error) {
	name, title, err := l.refTitle(ctx, ref, id)
	if err != nil {
		return nil, err
	}
	n := notice{Kind: kind, To: toAdmins, Title: what, Body: reason, Link: linkActivity, Attention: attention, About: title}
	if title != nil {
		n.Title, n.Link = what+": "+name, TitleLink(*title)
	}
	return []notice{n}, nil
}

func init() {
	onNotice(func(ctx context.Context, l lookup, e events.RequestCreated) ([]notice, error) {
		name, title, err := l.requestSubject(ctx, e.Request, e.Kind, e.Tmdb)
		if err != nil {
			return nil, err
		}
		if title == nil {
			name = someKind + humanize(e.Kind)
		}
		user, err := l.userName(ctx, e.User)
		return []notice{{
			Kind: events.KindRequestPending, To: toAdmins, Title: user + " requested " + name,
			Body: "Waiting for your approval.", Link: linkRequests, Attention: &attentionKey{domain.AttentionRequestPending, string(e.Request)},
		}}, err
	})
	onNotice(func(ctx context.Context, l lookup, e events.RequestApproved) ([]notice, error) {
		name, title, err := l.requestSubject(ctx, e.Request, e.Kind, e.Tmdb)
		return []notice{{
			Kind: events.KindRequestApproved, To: toUser, User: e.User, Title: name + " was approved",
			Body: "Magpie is looking for it now.", Link: requestLink(title),
		}}, err
	})
	onNotice(func(ctx context.Context, l lookup, e events.RequestDeclined) ([]notice, error) {
		name, _, err := l.requestSubject(ctx, e.Request, "", 0)
		return []notice{{
			Kind: events.KindRequestDeclined, To: toUser, User: e.User, Title: name + " was declined",
			Body: e.Reason, Link: linkRequests,
		}}, err
	})
	onNotice(func(ctx context.Context, l lookup, e events.RequestAvailable) ([]notice, error) {
		name, err := l.titleName(ctx, e.Title)
		return []notice{{
			Kind: events.KindRequestAvailable, To: toUser, User: e.User, Title: name + " is available",
			Body: "Ready to watch in Jellyfin.", Link: TitleLink(e.Title),
		}}, err
	})
	onNotice(func(ctx context.Context, l lookup, e events.IssueReported) ([]notice, error) {
		name, err := l.titleName(ctx, e.Title)
		if err != nil {
			return nil, err
		}
		user, err := l.userName(ctx, e.User)
		return []notice{{
			Kind: events.KindIssueReported, To: toAdmins, Title: "Issue reported on " + name,
			Body: fmt.Sprintf("%s reported a %s issue.", user, humanize(e.Kind)), Link: issueLink(e.Issue),
			Attention: &attentionKey{domain.AttentionIssueOpen, string(e.Issue)},
		}}, err
	})
	onNotice(func(ctx context.Context, l lookup, e events.IssueCommented) ([]notice, error) {
		name, err := l.issueTitle(ctx, e.Issue)
		if err != nil {
			return nil, err
		}
		n := notice{Kind: events.KindIssueReply, To: toUser, User: e.Reporter, Title: "New reply on your issue about " + name, Link: issueLink(e.Issue)}
		if e.Author == e.Reporter {
			n.To, n.User, n.Title = toAdmins, "", "New reply on the issue about "+name
		}
		return []notice{n}, nil
	})
	onNotice(func(ctx context.Context, l lookup, e events.IssueResolved) ([]notice, error) {
		name, err := l.issueTitle(ctx, e.Issue)
		return []notice{{
			Kind: events.KindIssueResolved, To: toUser, User: e.Reporter,
			Title: "Your issue about " + name + " was resolved", Link: issueLink(e.Issue),
		}}, err
	})

	onNotice(func(ctx context.Context, l lookup, e events.ImportFailed) ([]notice, error) {
		return l.failure(ctx, events.KindImportFailed, "Import failed", repositories.RefDownload, string(e.Download), e.Reason, &attentionKey{domain.AttentionImportStopped, string(e.Download)})
	})
	onNotice(func(ctx context.Context, l lookup, e events.DownloadFailed) ([]notice, error) {
		name, err := l.titleName(ctx, e.Title)
		return []notice{{
			Kind: events.KindDownloadFailed, To: toAdmins, Title: "Download failed: " + name, Body: e.Reason, Link: TitleLink(e.Title), ExternalOnly: true,
			About: &e.Title,
		}}, err
	})
	onNotice(func(ctx context.Context, l lookup, e events.JobFailed) ([]notice, error) {
		if e.Kind != domain.JobKindTranscode || !e.Final {
			return nil, nil
		}
		return l.failure(ctx, events.KindTranscodeFailed, "Transcode failed", repositories.RefMediaFile, string(e.MediaFile), e.Reason, &attentionKey{domain.AttentionTranscodeFailed, string(e.MediaFile)})
	})
	onNotice(func(_ context.Context, _ lookup, e events.ServiceHealthChanged) ([]notice, error) {
		if e.Healthy {
			return nil, nil
		}
		return []notice{{
			Kind: events.KindServiceUnreachable, To: toAdmins, Title: serviceName(e.Service) + " unreachable",
			Body: e.Error, Link: linkConnections, Attention: &attentionKey{domain.AttentionServiceDown, string(e.Service)},
		}}, nil
	})
	onNotice(func(ctx context.Context, l lookup, e events.AgentOffline) ([]notice, error) {
		name, err := l.s.agentName(ctx, e.Agent)
		n := notice{
			Kind: events.KindAgentOffline, To: toAdmins, Title: "Agent offline",
			Body: "An agent stopped answering. Its jobs go to other agents.", Link: linkAgents,
			Attention: &attentionKey{domain.AttentionAgentOffline, string(e.Agent)},
		}
		if name != "" {
			n.Title, n.Body = name+" offline", "It stopped answering. Its jobs go to other agents."
		}
		return []notice{n}, err
	})

	onNotice(func(ctx context.Context, l lookup, e events.ReleaseGrabbed) ([]notice, error) {
		name, err := l.titleName(ctx, e.Title)
		return []notice{{Kind: events.KindGrabbed, Title: "Grabbed " + name, Body: e.Release, Link: TitleLink(e.Title), About: &e.Title}}, err
	})
	onNotice(func(ctx context.Context, l lookup, e events.FileImported) ([]notice, error) {
		name, err := l.titleName(ctx, e.Title)
		return []notice{{Kind: events.KindImported, Title: "Imported " + name, Body: e.ReleaseName, Link: TitleLink(e.Title), About: &e.Title}}, err
	})
	onNotice(func(ctx context.Context, l lookup, e events.FileTranscoded) ([]notice, error) {
		name, title, err := l.refTitle(ctx, repositories.RefMediaFile, string(e.MediaFile))
		if err != nil || title == nil {
			return nil, err
		}
		n := notice{Kind: events.KindTranscoded, Title: "Transcoded " + name, Link: TitleLink(*title), About: title}
		if saved := savedPercentOf(e.OldSize, e.NewSize); saved != nil {
			n.Body = fmt.Sprintf("Saved %d%%.", *saved)
		}
		return []notice{n}, nil
	})
	onNotice(func(ctx context.Context, l lookup, e events.ReleaseRejected) ([]notice, error) {
		if e.BlockedFile == nil {
			return nil, nil
		}
		name, err := l.titleName(ctx, e.Title)
		return []notice{{
			Kind: events.KindBlockedFileRejected, Title: "Rejected a release for " + name,
			Body: e.Release + ": blocked file " + *e.BlockedFile, Link: TitleLink(e.Title), About: &e.Title,
		}}, err
	})
}
