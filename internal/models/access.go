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

// ScopeDetail is what a scope covers and who holds what in it
// (docs/access.md#a-scope-s-page).
type ScopeDetail struct {
	Scope Scope `json:"scope"`
	// Categories are those in the scope: its own (Own), and those under
	// them, which have it from them.
	Categories []ScopeCategory `json:"categories"`
	Vendors    []ScopeVendor   `json:"vendors"`
	// Assets counts those not archived that are in the scope.
	Assets  int           `json:"assets"`
	Holders []ScopeHolder `json:"holders"`
}

// ScopeCategory is a category in a scope.
type ScopeCategory struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id,omitempty"`
	// Own is set when the scope is put on the category itself, rather than
	// on one above it.
	Own bool `json:"own"`
}

// ScopeVendor is a vendor in a scope.
type ScopeVendor struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ScopeHolder is a user, API token or incoming hook that holds something
// in a scope through its roles.
type ScopeHolder struct {
	Kind        string            `json:"kind"`
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Permissions []string          `json:"permissions"`
	Roles       []ScopeHolderRole `json:"roles"`
}

// ScopeHolderRole is a role that gives a holder something in a scope:
// given everywhere, or given here.
type ScopeHolderRole struct {
	Name  string `json:"name"`
	Where string `json:"where"`
}

// AccessWarning is something that makes access other than it looks
// (docs/access.md#warnings), and what to change.
type AccessWarning struct {
	// Kind is empty_scope, outranked or dropped.
	Kind string `json:"kind"`
	// Holder is the holder it is about, for outranked and dropped.
	Holder *WarningHolder `json:"holder,omitempty"`
	// Holders are those given a role in an empty scope.
	Holders []WarningHolder `json:"holders,omitempty"`
	Role    string          `json:"role,omitempty"`
	Scopes  []string        `json:"scopes,omitempty"`
	ScopeID string          `json:"scope_id,omitempty"`
	// Permissions are those outranked, or those left out.
	Permissions []string `json:"permissions,omitempty"`
	// By are the roles, given everywhere, that outrank it.
	By      []string `json:"by,omitempty"`
	Message string   `json:"message"`
}

// WarningHolder is a holder a warning names.
type WarningHolder struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
}
