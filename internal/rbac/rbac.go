package rbac

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Standard permission keys.
const (
	PermAssetsRead       = "assets.read"
	PermAssetsWrite      = "assets.write"
	PermAssetsDelete     = "assets.delete"
	PermTemplatesManage  = "templates.manage"
	PermCategoriesManage = "categories.manage"
	// PermIconsManage changes what every icon is drawn with: the icon
	// library, the palette and the lexicon settings (docs/icons.md). Each
	// category's own icon is categories.manage.
	PermIconsManage    = "icons.manage"
	PermSettingsManage = "settings.manage"
	PermUsersManage    = "users.manage"
	PermLabelsPrint    = "labels.print"
	// PermStockRecord uses, restocks and flags stock without editing assets.
	PermStockRecord = "stock.record"
	// PermAssetsReport reports an asset needing maintenance or out of
	// service, without editing it.
	PermAssetsReport = "assets.report"
	// PermAssetsBorrow checks an asset out to oneself and back in.
	PermAssetsBorrow = "assets.borrow"
	// PermAssetsLend checks an asset out to anyone, and any loan back in.
	PermAssetsLend = "assets.lend"
	// PermReportsManage creates, edits and deletes saved reports.
	PermReportsManage = "reports.manage"
	// PermAssetsTrack sees the people around assets: who borrowed them, who
	// changed them, and the loans list.
	PermAssetsTrack = "assets.track"
	// PermAssetsScan looks an asset up by its code, and sees its scan page.
	PermAssetsScan = "assets.scan"
	// PermAssetsHook triggers hooks on assets, such as Identify.
	PermAssetsHook = "assets.hook"
	// PermEventsRead receives events live, as devices do (docs/hooks.md).
	PermEventsRead = "events.read"
	// PermFlowsManage makes and changes flows (docs/flows.md).
	PermFlowsManage = "flows.manage"
	// PermFlowsRun runs flows, in the scopes of their categories.
	PermFlowsRun = "flows.run"
	// PermVendorsManage creates and edits vendors (docs/vendors.md), in
	// the scopes they are in.
	PermVendorsManage = "vendors.manage"
	// PermCommentsWrite writes comments on what one may read, in its
	// scopes, and edits and deletes one's own (docs/comments.md).
	PermCommentsWrite = "comments.write"
	// PermCommentsModerate deletes anyone's comments, in the scopes of what
	// they are on.
	PermCommentsModerate = "comments.moderate"
	// PermPurchasesRead sees what an asset cost: its price, currency, order
	// number and invoice (docs/data-model.md#purchases), in the scopes held.
	PermPurchasesRead = "purchases.read"
	// PermPeopleAdd adds people without accounts, to name in person fields
	// (docs/data-model.md#person-fields). users.manage includes it.
	PermPeopleAdd = "people.add"
	// PermRolesGive gives and takes away roles narrowed to the scopes it is
	// held in, never one holding what the holder may not do there, and
	// touches no assignment reaching past them (#443,
	// docs/access.md#giving-roles-in-an-area). Accounts are users.manage's.
	PermRolesGive = "roles.give"
	// PermAssetsConfirm moves an asset from draft to confirmed
	// (docs/review.md), in the scopes held, and files new ones as confirmed.
	PermAssetsConfirm = "assets.confirm"
	// PermAssetsVerify moves a confirmed asset to verified, or back to
	// draft with a note saying why, in the scopes held.
	PermAssetsVerify = "assets.verify"
	// PermAssistantUse shows the assistant beside the page (docs/assistant.md),
	// which acts as its person with their own permissions. It is not
	// scopable.
	PermAssistantUse = "assistant.use"
	// PermLasersRun starts a laser's job, traces its outline, and resumes
	// it (docs/printing.md#lasers): BAM!'s Start, for a person at the
	// machine. An assistant, a flow or an incoming hook never may, whatever
	// it holds. It is not scopable.
	PermLasersRun = "lasers.run"
	// PermTermsManage adds, changes and removes the related terms search
	// expands through, their links, and imports of them
	// (docs/data-model.md#related-terms), from the web app or a person's
	// own assistant over MCP. It is not scopable.
	PermTermsManage = "terms.manage"
	// PermSearchesShare shares a person's saved search with everyone who
	// can read assets (docs/data-model.md#saved-searches). Saving one for
	// themselves needs only assets.read. It is not scopable.
	PermSearchesShare = "searches.share"
)

var (
	// ErrAntiLockoutTriggered is returned when an action would leave zero active users with users.manage.
	ErrAntiLockoutTriggered = errors.New("anti-lockout guard: operation rejected because at least one active user must retain 'users.manage'")
)

// AllPermissions returns the comprehensive list of core system permissions.
func AllPermissions() []string {
	return []string{
		PermAssetsRead,
		PermAssetsWrite,
		PermAssetsDelete,
		PermTemplatesManage,
		PermCategoriesManage,
		PermIconsManage,
		PermSettingsManage,
		PermUsersManage,
		PermLabelsPrint,
		PermStockRecord,
		PermAssetsReport,
		PermAssetsBorrow,
		PermAssetsLend,
		PermReportsManage,
		PermAssetsTrack,
		PermAssetsScan,
		PermAssetsHook,
		PermEventsRead,
		PermFlowsManage,
		PermFlowsRun,
		PermVendorsManage,
		PermCommentsWrite,
		PermCommentsModerate,
		PermPurchasesRead,
		PermPeopleAdd,
		PermAssetsConfirm,
		PermAssetsVerify,
		PermAssistantUse,
		PermLasersRun,
		PermTermsManage,
		PermSearchesShare,
		PermRolesGive,
	}
}

// ResolveUnionPermissions implements the Union Principle:
// When a user is assigned multiple roles, their effective permissions are the
// strict union of all granted rights across all assigned roles.
func ResolveUnionPermissions(rolePermissionSets ...[]string) map[string]bool {
	effective := make(map[string]bool)
	for _, perms := range rolePermissionSets {
		for _, p := range perms {
			if p != "" {
				effective[p] = true
			}
		}
	}
	return effective
}

// HasPermission reports whether effective holds perm in all scopes, or, for
// a scopable permission, in at least one: enough to reach the pages and
// endpoints it opens, which then check each asset with Allows.
func HasPermission(effective map[string]bool, perm string) bool {
	if effective[perm] {
		return true
	}
	if !Scopable(perm) {
		return false
	}
	for k, ok := range effective {
		if _, key, scoped := strings.Cut(k, ScopeSeparator); ok && scoped && key == perm {
			return true
		}
	}
	return false
}

// Allows reports whether effective holds perm for an asset in these scopes:
// in all scopes, or in any one of them, since permissions add up.
func Allows(effective map[string]bool, perm string, scopes []string) bool {
	if effective[perm] {
		return true
	}
	if !Scopable(perm) {
		return false
	}
	for _, s := range scopes {
		if effective[s+ScopeSeparator+perm] {
			return true
		}
	}
	return false
}

// Scoped permissions (docs/access.md) are written scope:key, as tools:assets.read;
// a key alone holds in every scope.
const ScopeSeparator = ":"

// DefaultScope is the reserved scope of assets that none of their
// categories, nor any ancestor of theirs, puts in a scope.
const DefaultScope = "default"

// scopable are the permissions a role may hold in some scopes only: those
// acting on assets, reviewing them, seeing what they cost, running flows, which act on
// them, managing vendors, which are in scopes as assets are, and writing
// and moderating comments, in the scopes of what they are on.
var scopable = map[string]bool{
	PermAssetsRead: true, PermAssetsWrite: true, PermAssetsDelete: true,
	PermAssetsReport: true, PermAssetsBorrow: true, PermAssetsLend: true,
	PermAssetsTrack:      true,
	PermAssetsScan:       true,
	PermAssetsHook:       true,
	PermEventsRead:       true,
	PermStockRecord:      true,
	PermFlowsRun:         true,
	PermVendorsManage:    true,
	PermCommentsWrite:    true,
	PermCommentsModerate: true,
	PermPurchasesRead:    true,
	PermAssetsConfirm:    true,
	PermAssetsVerify:     true,
	// What an area's admin does in its area (#442): each endpoint checks the
	// thing it acts on, and what every area shares stays for those who hold
	// the permission everywhere.
	PermLabelsPrint:      true,
	PermCategoriesManage: true,
	PermTemplatesManage:  true,
	PermFlowsManage:      true,
	PermReportsManage:    true,
	PermSearchesShare:    true,
	PermRolesGive:        true,
}

// Scopable reports whether perm may be held in some scopes only.
func Scopable(perm string) bool { return scopable[perm] }

// Narrow gives what a role's keys grant through an assignment narrowed to
// scopes (docs/access.md): a scopable permission held in every scope is held in
// each of those scopes; one held in some scopes, in those both name; and a
// permission that is not scopable is dropped, so a role narrowed to a scope
// never manages what lies outside it. No scopes leaves keys as they are.
func Narrow(keys []string, scopes []string) []string {
	if len(scopes) == 0 {
		return keys
	}
	in := map[string]bool{}
	for _, s := range scopes {
		in[s] = true
	}
	seen := map[string]bool{}
	var out []string
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for _, k := range keys {
		scope, perm := SplitKey(k)
		switch {
		case !Scopable(perm):
		case scope == "":
			for _, s := range scopes {
				add(s + ScopeSeparator + perm)
			}
		case in[scope]:
			add(k)
		}
	}
	sort.Strings(out)
	return out
}

// NarrowedOut lists the keys of a role that an assignment narrowed to
// scopes leaves out entirely: those not scopable, and those held only in
// scopes it does not name.
func NarrowedOut(keys []string, scopes []string) []string {
	if len(scopes) == 0 {
		return nil
	}
	kept := map[string]bool{}
	for _, k := range Narrow(keys, scopes) {
		_, perm := SplitKey(k)
		kept[perm] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, k := range keys {
		if _, perm := SplitKey(k); !kept[perm] && !seen[perm] {
			seen[perm] = true
			out = append(out, perm)
		}
	}
	sort.Strings(out)
	return out
}

// SplitKey splits a role's permission key into its scope, empty for every
// scope, and its permission.
func SplitKey(key string) (scope, perm string) {
	if s, p, ok := strings.Cut(key, ScopeSeparator); ok {
		return s, p
	}
	return "", key
}

// ValidScopeName reports whether name can name a scope: 1 to 64 lowercase
// letters, digits, - and _, starting with a letter or digit.
func ValidScopeName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case (r == '-' || r == '_') && i > 0:
		default:
			return false
		}
	}
	return true
}

// EffectiveScopes are the scopes of an asset in these categories: those of
// the categories and every ancestor of theirs, sorted, or the default scope
// when there are none. parent gives a category's parent, empty at the top,
// and own a category's own scopes.
func EffectiveScopes(categoryIDs []string, parent func(string) string, own func(string) []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range categoryIDs {
		for id, depth := c, 0; id != "" && depth < 100; id, depth = parent(id), depth+1 {
			for _, s := range own(id) {
				if !seen[s] {
					seen[s] = true
					out = append(out, s)
				}
			}
		}
	}
	if len(out) == 0 {
		return []string{DefaultScope}
	}
	sort.Strings(out)
	return out
}

// ValidateAntiLockout enforces the Anti-Lockout Rule:
// System operations must reject any deletion, deactivation, or role removal
// that results in zero active users possessing the `users.manage` permission.
//
// Parameters:
//   - activeAdminsCount: current number of active users possessing PermUsersManage
//   - willRemoveAdmin: whether this specific operation will deactivate, delete,
//     or revoke PermUsersManage from an active user who currently has it.
func ValidateAntiLockout(activeAdminsCount int, willRemoveAdmin bool) error {
	if willRemoveAdmin && activeAdminsCount <= 1 {
		return fmt.Errorf("%w (currently %d active user(s) with %s)", ErrAntiLockoutTriggered, activeAdminsCount, PermUsersManage)
	}
	return nil
}

// The public role is everyone's, signed in or not (docs/access.md), and its
// scope, on no categories until some are put in it, holds what it may see.
const (
	PublicRole  = "public"
	PublicScope = "public"
)

// PublicAllowed reports whether the public role may hold perm: signed-out
// visitors may look, never change anything.
func PublicAllowed(perm string) bool {
	return perm == PermAssetsRead || perm == PermAssetsScan || perm == PermPurchasesRead
}
