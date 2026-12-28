package domain

type Permissions struct {
	AutoApproveMovies  bool `json:"autoApproveMovies"`
	AutoApproveTV      bool `json:"autoApproveTv"`
	ViewOthersRequests bool `json:"viewOthersRequests"`
	ReportIssues       bool `json:"reportIssues"`
	ManageFiles        bool `json:"manageFiles"`
}

// Principal is the signed-in user. Identity's middleware sets it and every controller reads it.
type Principal struct {
	User UserID `json:"user"`
	// Session is the hash of the session token. It is empty for an API key.
	Session     string      `json:"session"`
	Admin       bool        `json:"admin"`
	Permissions Permissions `json:"permissions"`
}
