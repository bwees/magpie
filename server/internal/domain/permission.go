package domain

// Permission is what a route needs from the signed-in user.
type Permission string

const (
	PermissionAdmin Permission = "admin"
	// PermissionManageFiles is for the media files of a title. The service also checks the title.
	PermissionManageFiles Permission = "manage_files"
)

func (Permission) Values() []Permission { return []Permission{PermissionAdmin, PermissionManageFiles} }

// Can decides if the user can call a route.
func (p Principal) Can(permission string) bool {
	return p.Admin || Permission(permission) == PermissionManageFiles && p.Permissions.ManageFiles
}
