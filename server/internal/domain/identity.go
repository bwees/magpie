package domain

type Role string

const (
	RoleAdmin     Role = "ADMIN"
	RoleRequester Role = "REQUESTER"
)

func (Role) Values() []Role { return []Role{RoleAdmin, RoleRequester} }

type User struct {
	ID          UserID
	Username    string
	DisplayName string
	Role        Role
	// Permissions reads all true for admins, whatever the stored toggles are.
	Permissions    Permissions
	JellyfinUserID *string
	LocalAdmin     bool
	Disabled       bool
	// OnlyOwnTitles is the user's choice to see only the titles in their own library, in Jellyfin and in
	// their notifications.
	OnlyOwnTitles bool
}

func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

// QuickConnectStatus is the state of a Quick Connect sign-in as the browser polls it.
type QuickConnectStatus string

const (
	QuickConnectPending  QuickConnectStatus = "PENDING"
	QuickConnectApproved QuickConnectStatus = "APPROVED"
)

func (QuickConnectStatus) Values() []QuickConnectStatus {
	return []QuickConnectStatus{QuickConnectPending, QuickConnectApproved}
}

var AllPermissions = Permissions{AutoApproveMovies: true, AutoApproveTV: true, ViewOthersRequests: true, ReportIssues: true, ManageFiles: true}
