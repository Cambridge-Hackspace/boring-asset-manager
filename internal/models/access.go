package models

// Access is what a holder can do, where, and why (docs/access.md#effective-access).
type Access struct {
	// Kind is user, token or hook; a kiosk is its token.
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
	// Active is false for a user who is deactivated or archived, a revoked
	// token, a personal token whose user is, or a disabled incoming hook:
	// what it holds is listed, and nothing is granted.
	Active bool `json:"active"`
	// ActsAsUser names the user a personal token acts as: its assignments
	// are that user's.
	ActsAsUser string `json:"acts_as_user,omitempty"`
	// Grants are the permissions held, in the order permissions are listed.
	Grants []AccessGrant `json:"grants"`
	// Assignments are the roles given, the public role last.
	Assignments []AccessAssignment `json:"assignments"`
}

// AccessGrant is one permission a holder holds: everywhere, or in some
// scopes, and the assignments that give it.
type AccessGrant struct {
	Permission string         `json:"permission"`
	Everywhere bool           `json:"everywhere"`
	Scopes     []string       `json:"scopes,omitempty"`
	From       []AccessSource `json:"from"`
}

// AccessSource is an assignment that gives a grant.
type AccessSource struct {
	RoleID   string   `json:"role_id"`
	RoleName string   `json:"role_name"`
	Scopes   []string `json:"scopes,omitempty"`
}

// AccessAssignment is a role given to a holder: narrowed to Scopes, or in
// every scope its permissions name when there are none.
type AccessAssignment struct {
	RoleID   string   `json:"role_id"`
	RoleName string   `json:"role_name"`
	Scopes   []string `json:"scopes,omitempty"`
	// Public marks the public role, which everyone holds.
	Public bool `json:"public,omitempty"`
	// Grants are its keys as the assignment narrows them: key, or scope:key.
	Grants []string `json:"grants"`
	// LeftOut are the role's permissions narrowing drops.
	LeftOut []string `json:"left_out,omitempty"`
}
