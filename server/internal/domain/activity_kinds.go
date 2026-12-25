package domain

// KindScope says which role may subscribe to a notification kind.
type KindScope string

const (
	ScopeRequester KindScope = "REQUESTER"
	ScopeAdmin     KindScope = "ADMIN"
)

func (KindScope) Values() []KindScope { return []KindScope{ScopeRequester, ScopeAdmin} }
