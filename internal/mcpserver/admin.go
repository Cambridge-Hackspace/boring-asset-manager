package mcpserver

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type userIn struct {
	ID string `json:"id" jsonschema:"the user, from list_users"`
}

type previewAccessIn struct {
	Roles []struct {
		RoleID   string   `json:"role_id"`
		ScopeIDs []string `json:"scope_ids,omitempty" jsonschema:"scopes from list_scopes to narrow the role to; none for every scope"`
	} `json:"roles" jsonschema:"the roles, from list_roles, each in every scope or narrowed to some"`
}

type holderIn struct {
	Kind string `json:"kind" jsonschema:"user, token or hook"`
	ID   string `json:"id" jsonschema:"the user (list_users), API token (list_tokens) or incoming hook (list_incoming_hooks)"`
}

type userRolesIn struct {
	ID      string   `json:"id" jsonschema:"the user, from list_users"`
	RoleIDs []string `json:"role_ids,omitempty" jsonschema:"roles held in every scope their permissions name"`
	Roles   []struct {
		RoleID   string   `json:"role_id"`
		ScopeIDs []string `json:"scope_ids,omitempty" jsonschema:"scopes from list_scopes to narrow the role to; none for every scope"`
	} `json:"roles,omitempty" jsonschema:"roles each narrowed to some scopes; the same role twice is held over both's scopes"`
}

type roleIn struct {
	ID          string   `json:"id,omitempty" jsonschema:"the role to change; empty to make one"`
	Name        *string  `json:"name,omitempty"`
	Description *string  `json:"description,omitempty"`
	Permissions []string `json:"permissions,omitempty" jsonschema:"the whole list, replacing what it holds: keys such as assets.read, or scope:key for one scope"`
	// RequiresTwoFactor, left out, keeps what the role has.
	RequiresTwoFactor *bool `json:"requires_two_factor,omitempty" jsonschema:"whether whoever holds it must sign in with a second factor"`
}

type channelIn struct {
	ID      string            `json:"id,omitempty" jsonschema:"the channel to change; empty to make one"`
	Name    *string           `json:"name,omitempty"`
	Driver  string            `json:"driver,omitempty" jsonschema:"for a new channel: discord, mqtt, …, from list_channel_drivers"`
	Options map[string]string `json:"options,omitempty" jsonschema:"the driver's options to set; secrets, such as a webhook URL, are kept when left out"`
	Enabled *bool             `json:"enabled,omitempty"`
	Events  []string          `json:"events,omitempty" jsonschema:"the event kinds it announces, the whole list"`
}

func adminTools() []tool {
	users := []string{rbac.PermUsersManage}
	settings := []string{rbac.PermSettingsManage}
	return []tool{
		// People.
		simple(&mcp.Tool{Name: "list_users", Description: "Every user who is not archived: name, email, whether active, and their roles, with the scopes any is narrowed to.",
			Annotations: readOnly("List users")}, "GET /api/v1/users", users,
			func(none) (request, error) { return request{path: "/api/v1/users"}, nil },
			func(_ none, out map[string]any) string { return fmt.Sprintf("%d users.", count(out, "users")) }),
		simple(&mcp.Tool{Name: "create_user", Description: "Make an account: email, name and a first password (8 to 72 bytes), active unless said; " +
			"or, with invite and no password, email them an invitation to set one or sign in through a provider.",
			Annotations: changes("Create a user", false)}, "POST /api/v1/users", users,
			func(in struct {
				Email    string `json:"email"`
				Name     string `json:"name"`
				Password string `json:"password,omitempty"`
				Active   *bool  `json:"is_active,omitempty"`
				Invite   bool   `json:"invite,omitempty" jsonschema:"email an invitation instead of setting a password"`
			}) (request, error) {
				return request{path: "/api/v1/users", body: map[string]any{"email": in.Email, "name": in.Name, "password": in.Password, "is_active": in.Active, "invite": in.Invite}}, nil
			},
			func(_ struct {
				Email    string `json:"email"`
				Name     string `json:"name"`
				Password string `json:"password,omitempty"`
				Active   *bool  `json:"is_active,omitempty"`
				Invite   bool   `json:"invite,omitempty" jsonschema:"email an invitation instead of setting a password"`
			}, out map[string]any) string {
				return fmt.Sprintf("Made the account for %q.", nameOf(out, "user"))
			}),
		simple(&mcp.Tool{Name: "set_user_active", Description: "Turn an account on or off. Off signs them out and revokes their assistants. Refused if no one active could manage users after.",
			Annotations: destroys("Turn an account on or off", true)}, "PATCH /api/v1/users/{id}/status", users,
			func(in struct {
				ID     string `json:"id"`
				Active bool   `json:"is_active"`
			}) (request, error) {
				return request{path: pathOf("/api/v1/users/{id}/status", in.ID), body: map[string]bool{"is_active": in.Active}}, need(in.ID, "id")
			},
			func(in struct {
				ID     string `json:"id"`
				Active bool   `json:"is_active"`
			}, _ map[string]any) string {
				if in.Active {
					return "Turned the account on."
				}
				return "Turned the account off."
			}),
		simple(&mcp.Tool{Name: "archive_user", Description: "Archive someone who has left: they cannot sign in, their loans stay theirs. Refused if no one could manage users after.",
			Annotations: destroys("Archive a user", true)}, "DELETE /api/v1/users/{id}", users,
			func(in userIn) (request, error) {
				return request{path: pathOf("/api/v1/users/{id}", in.ID)}, need(in.ID, "id")
			},
			func(userIn, map[string]any) string { return "Archived the user." }),
		simple(&mcp.Tool{Name: "clear_sign_in_delay", Description: "Let someone sign in again at once, when too many wrong passwords hold their sign-ins back " +
			"(list_users gives sign_in_delayed_until). Only for someone who asked: the delay is there in case another is guessing their password.",
			Annotations: changes("Clear a sign-in delay", true)}, "DELETE /api/v1/users/{id}/sign-in-delay", users,
			func(in userIn) (request, error) {
				return request{path: pathOf("/api/v1/users/{id}/sign-in-delay", in.ID)}, need(in.ID, "id")
			},
			func(userIn, map[string]any) string { return "They can sign in again at once." }),
		simple(&mcp.Tool{Name: "reset_user_factors", Description: "Remove someone's second factors (their authenticator app), for one who has lost it, and sign them out everywhere: " +
			"they sign in with their password alone until they set one up again. list_users gives two_factor. Only for someone who asked, and is who they say.",
			Annotations: destroys("Remove second factors", true)}, "DELETE /api/v1/users/{id}/factors", users,
			func(in userIn) (request, error) {
				return request{path: pathOf("/api/v1/users/{id}/factors", in.ID)}, need(in.ID, "id")
			},
			func(userIn, map[string]any) string {
				return "Removed their second factors; they are signed out everywhere."
			}),
		simple(&mcp.Tool{Name: "merge_person", Description: "Merge a person without an account (list_users gives can_sign_in false) into another person, by user ID: " +
			"every person field naming them names the other instead, each asset's history saying so, and they leave the user list.",
			Annotations: destroys("Merge a person", true)}, "POST /api/v1/users/{id}/merge", users,
			func(in mergePersonIn) (request, error) {
				if in.Into == "" {
					return request{}, fmt.Errorf("into is required: the user ID to merge them into")
				}
				return request{path: pathOf("/api/v1/users/{id}/merge", in.ID), body: map[string]string{"into": in.Into}}, need(in.ID, "id")
			},
			func(_ mergePersonIn, out map[string]any) string {
				return fmt.Sprintf("Merged them: %v assets now name the other person.", out["assets"])
			}),
		simple(&mcp.Tool{Name: "set_user_name", Description: "Change someone's name, as others see them.",
			Annotations: changes("Rename a user", true)}, "PUT /api/v1/users/{id}/name", users,
			func(in struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}) (request, error) {
				return request{path: pathOf("/api/v1/users/{id}/name", in.ID), body: map[string]string{"name": in.Name}}, need(in.ID, "id")
			},
			func(_ struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}, out map[string]any) string {
				return fmt.Sprintf("Now named %q.", nameOf(out, "user"))
			}),
		simple(&mcp.Tool{Name: "set_user_password", Description: "Set someone else's password, for one who has forgotten theirs; it signs them out everywhere. Never your own person's: that is theirs to change, signed in.",
			Annotations: destroys("Set a password", true)}, "PUT /api/v1/users/{id}/password", users,
			func(in struct {
				ID       string `json:"id"`
				Password string `json:"password" jsonschema:"8 to 72 bytes; tell it to them some safe way"`
			}) (request, error) {
				return request{path: pathOf("/api/v1/users/{id}/password", in.ID), body: map[string]string{"password": in.Password}}, need(in.ID, "id")
			},
			func(struct {
				ID       string `json:"id"`
				Password string `json:"password" jsonschema:"8 to 72 bytes; tell it to them some safe way"`
			}, map[string]any) string {
				return "Set; they are signed out everywhere."
			}),
		simple(&mcp.Tool{Name: "set_user_roles", Description: "The roles someone holds, the whole list, each in every scope or narrowed to some: narrowed, a role grants its asset permissions " +
			"in those scopes only, and none of its others (users.manage, labels.print, …). Refused if no one active could manage users after.",
			Annotations: destroys("Set roles", true)}, "PUT /api/v1/users/{id}/roles", users,
			func(in userRolesIn) (request, error) {
				roles := make([]map[string]any, 0, len(in.RoleIDs)+len(in.Roles))
				for _, id := range in.RoleIDs {
					roles = append(roles, map[string]any{"role_id": id, "scope_ids": []string{}})
				}
				for _, a := range in.Roles {
					scopes := a.ScopeIDs
					if scopes == nil {
						scopes = []string{}
					}
					roles = append(roles, map[string]any{"role_id": a.RoleID, "scope_ids": scopes})
				}
				return request{path: pathOf("/api/v1/users/{id}/roles", in.ID), body: map[string]any{"roles": roles}}, need(in.ID, "id")
			},
			func(_ userRolesIn, out map[string]any) string {
				return fmt.Sprintf("They hold %d roles.", count(out, "roles"))
			}),

		simple(&mcp.Tool{Name: "invite_user", Description: "Email someone an invitation, again, to set a password or sign in through a provider. The one sent before stops working.",
			Annotations: changes("Invite a user", false)}, "POST /api/v1/users/{id}/invite", users,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/users/{id}/invite", in.ID)}, need(in.ID, "id")
			},
			func(_ idIn, out map[string]any) string { return fmt.Sprint(out["message"]) + "." }),

		simple(&mcp.Tool{Name: "holder_access", Description: "What a user, API token (a kiosk is its token) or incoming hook can do, where, and which of their roles gives each: every role they hold, each in every scope or narrowed to some, added up as the server adds them, with what narrowing leaves out.",
			Annotations: readOnly("Show what a holder can do")}, "GET /api/v1/access/{kind}/{id}", users,
			func(in holderIn) (request, error) {
				if err := need(in.Kind, "kind"); err != nil {
					return request{}, err
				}
				return request{path: pathOf("/api/v1/access/{kind}/{id}", in.Kind, in.ID)}, need(in.ID, "id")
			},
			func(_ holderIn, out map[string]any) string {
				a, _ := out["access"].(map[string]any)
				grants, _ := a["grants"].([]any)
				if active, _ := a["active"].(bool); !active {
					return fmt.Sprintf("%v is not active, so holds nothing.", a["name"])
				}
				return fmt.Sprintf("%v holds %d permissions.", a["name"], len(grants))
			}),

		simple(&mcp.Tool{Name: "access_warnings", Description: "What makes access other than it looks: scopes someone is given a role in that are on no category (so allow nothing), roles given in some scopes whose permissions another role of the same holder gives everywhere, and roles given in some scopes that leave permissions out. Each says what to change.",
			Annotations: readOnly("Access warnings")}, "GET /api/v1/access/warnings", users,
			func(none) (request, error) { return request{path: "/api/v1/access/warnings"}, nil },
			func(_ none, out map[string]any) string { return fmt.Sprintf("%d warnings.", count(out, "warnings")) }),
		simple(&mcp.Tool{Name: "preview_access", Description: "What roles would let someone do, each in every scope or narrowed to some, before they are given: the same answer as holder_access, for roles not given yet. Changes nothing.",
			Annotations: readOnly("Preview what roles grant")}, "POST /api/v1/access/preview", users,
			func(in previewAccessIn) (request, error) {
				roles := []map[string]any{}
				for _, a := range in.Roles {
					scopes := a.ScopeIDs
					if scopes == nil {
						scopes = []string{}
					}
					roles = append(roles, map[string]any{"role_id": a.RoleID, "scope_ids": scopes})
				}
				return request{path: "/api/v1/access/preview", body: map[string]any{"roles": roles}}, nil
			},
			func(_ previewAccessIn, out map[string]any) string {
				a, _ := out["access"].(map[string]any)
				grants, _ := a["grants"].([]any)
				return fmt.Sprintf("They would hold %d permissions.", len(grants))
			}),

		// Roles and scopes.
		simple(&mcp.Tool{Name: "list_roles", Description: "The roles, with their permissions, how many people hold each, and which are built in.",
			Annotations: readOnly("List roles")}, "GET /api/v1/roles", users,
			func(none) (request, error) { return request{path: "/api/v1/roles"}, nil },
			func(_ none, out map[string]any) string { return fmt.Sprintf("%d roles.", count(out, "roles")) }),
		define(&mcp.Tool{Name: "save_role", Description: "Make a role, or change one: its name, description, permissions (the whole list), or whether its holders must sign in with a second factor. A role holds permissions; where it applies is chosen when it is given (set_user_roles narrows it to scopes), so scope:key is refused, except in the public role's. The admin role cannot change.",
			Annotations: destroys("Save a role", true)}, []string{"POST /api/v1/roles", "PUT /api/v1/roles/{id}"}, users,
			func(ctx context.Context, e *env, in roleIn) (reply[map[string]any], error) {
				out := map[string]any{}
				c := given(map[string]any{"name": in.Name, "description": in.Description})
				if in.Permissions != nil {
					c["permissions"] = in.Permissions
				}
				if in.RequiresTwoFactor != nil {
					c["requires_two_factor"] = *in.RequiresTwoFactor
				}
				if in.ID == "" {
					if err := e.call(ctx, http.MethodPost, "/api/v1/roles", c, &out); err != nil {
						return reply[map[string]any]{}, err
					}
					return say(out, "Made the role %q.", nameOf(out, "role"))
				}
				var list struct {
					Roles []map[string]any `json:"roles"`
				}
				if err := e.call(ctx, http.MethodGet, "/api/v1/roles", nil, &list); err != nil {
					return reply[map[string]any]{}, err
				}
				var current map[string]any
				for _, r := range list.Roles {
					if r["id"] == in.ID {
						current = r
					}
				}
				if current == nil {
					return reply[map[string]any]{}, fmt.Errorf("no role has the ID %q", in.ID)
				}
				body, _ := merged(map[string]any{"name": current["name"], "description": current["description"], "permissions": current["permissions"]}, c)
				if err := e.call(ctx, http.MethodPut, pathOf("/api/v1/roles/{id}", in.ID), body, &out); err != nil {
					return reply[map[string]any]{}, err
				}
				return say(out, "Saved the role %q.", nameOf(out, "role"))
			}),
		simple(&mcp.Tool{Name: "delete_role", Description: "Delete a role, taking it from everyone who holds it.", Annotations: destroys("Delete a role", true)}, "DELETE /api/v1/roles/{id}", users,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/roles/{id}", in.ID)}, need(in.ID, "id")
			},
			func(idIn, map[string]any) string { return "Deleted the role." }),
		simple(&mcp.Tool{Name: "list_scopes", Description: "The scopes: labels on categories that roles hold permissions in, with how many categories and roles use each, and how many roles of users and tokens are narrowed to each.",
			Annotations: readOnly("List scopes")}, "GET /api/v1/scopes", []string{rbac.PermUsersManage, rbac.PermCategoriesManage},
			func(none) (request, error) { return request{path: "/api/v1/scopes"}, nil },
			func(_ none, out map[string]any) string { return fmt.Sprintf("%d scopes.", count(out, "scopes")) }),
		define(&mcp.Tool{Name: "save_scope", Description: "Make a scope, or rename one (its permissions in roles, and roles narrowed to it, follow): 1 to 64 lowercase letters, digits, - and _.",
			Annotations: changes("Save a scope", true)}, []string{"POST /api/v1/scopes", "PUT /api/v1/scopes/{id}"}, users,
			func(ctx context.Context, e *env, in struct {
				ID   string `json:"id,omitempty"`
				Name string `json:"name"`
			}) (reply[map[string]any], error) {
				method, path := http.MethodPost, "/api/v1/scopes"
				if in.ID != "" {
					method, path = http.MethodPut, pathOf("/api/v1/scopes/{id}", in.ID)
				}
				out := map[string]any{}
				if err := e.call(ctx, method, path, map[string]string{"name": in.Name}, &out); err != nil {
					return reply[map[string]any]{}, err
				}
				return say(out, "Saved the scope %q.", nameOf(out, "scope"))
			}),
		simple(&mcp.Tool{Name: "delete_scope", Description: "Delete a scope no category, role, user or token uses.", Annotations: destroys("Delete a scope", true)}, "DELETE /api/v1/scopes/{id}", users,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/scopes/{id}", in.ID)}, need(in.ID, "id")
			},
			func(idIn, map[string]any) string { return "Deleted the scope." }),
		simple(&mcp.Tool{Name: "set_category_scopes", Description: "A category's own scopes, the whole list, passed down to its subcategories: who may reach its assets. public lets anyone see them.",
			Annotations: destroys("Set a category's scopes", true)}, "PUT /api/v1/categories/{id}/scopes", users,
			func(in struct {
				CategoryID string   `json:"category_id"`
				ScopeIDs   []string `json:"scope_ids"`
			}) (request, error) {
				ids := in.ScopeIDs
				if ids == nil {
					ids = []string{}
				}
				return request{path: pathOf("/api/v1/categories/{id}/scopes", in.CategoryID), body: map[string]any{"scope_ids": ids}}, need(in.CategoryID, "category_id")
			},
			func(in struct {
				CategoryID string   `json:"category_id"`
				ScopeIDs   []string `json:"scope_ids"`
			}, _ map[string]any) string {
				return fmt.Sprintf("It is in %d scopes.", len(in.ScopeIDs))
			}),
		simple(&mcp.Tool{Name: "scope_detail", Description: "What a scope covers (its own categories, those under them, its vendors, how many assets) and who holds what in it: each user, API token or incoming hook whose roles reach it, the permissions they hold there, and the roles that give them, given everywhere or here.",
			Annotations: readOnly("Show a scope")}, "GET /api/v1/scopes/{id}", users,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/scopes/{id}", in.ID)}, need(in.ID, "id")
			},
			func(_ idIn, out map[string]any) string {
				cats, _ := out["categories"].([]any)
				holders, _ := out["holders"].([]any)
				return fmt.Sprintf("On %d categories, %v assets; %d holders hold something in it.", len(cats), out["assets"], len(holders))
			}),
		simple(&mcp.Tool{Name: "set_scope_categories", Description: "Put a scope on exactly these categories, the whole list, taking it off any other: each passes it down to its subcategories.",
			Annotations: destroys("Set a scope's categories", true)}, "PUT /api/v1/scopes/{id}/categories", users,
			func(in struct {
				ScopeID     string   `json:"scope_id"`
				CategoryIDs []string `json:"category_ids"`
			}) (request, error) {
				ids := in.CategoryIDs
				if ids == nil {
					ids = []string{}
				}
				return request{path: pathOf("/api/v1/scopes/{id}/categories", in.ScopeID), body: map[string]any{"category_ids": ids}}, need(in.ScopeID, "scope_id")
			},
			func(in struct {
				ScopeID     string   `json:"scope_id"`
				CategoryIDs []string `json:"category_ids"`
			}, _ map[string]any) string {
				return fmt.Sprintf("It is on %d categories of its own.", len(in.CategoryIDs))
			}),
		simple(&mcp.Tool{Name: "list_live_connections", Description: "The devices and people connected for live events now, on every server, by token or user.",
			Annotations: readOnly("Live connections")}, "GET /api/v1/tokens/connections", users,
			func(none) (request, error) { return request{path: "/api/v1/tokens/connections"}, nil },
			func(_ none, out map[string]any) string {
				return fmt.Sprintf("%d connections.", count(out, "connections"))
			}),

		// Notification channels.
		simple(&mcp.Tool{Name: "list_channel_drivers", Description: "The kinds of notification channel, with their options (which are secret), and the event kinds channels can announce.",
			Annotations: readOnly("Channel drivers")}, "GET /api/v1/notifiers/drivers", settings,
			func(none) (request, error) { return request{path: "/api/v1/notifiers/drivers"}, nil },
			func(_ none, out map[string]any) string { return fmt.Sprintf("%d drivers.", count(out, "drivers")) }),
		simple(&mcp.Tool{Name: "list_channels", Description: "The notification channels. Secrets, such as webhook URLs, show only as set or not.",
			Annotations: readOnly("List channels")}, "GET /api/v1/notifiers", settings,
			func(none) (request, error) { return request{path: "/api/v1/notifiers"}, nil },
			func(_ none, out map[string]any) string { return fmt.Sprintf("%d channels.", count(out, "channels")) }),
		simple(&mcp.Tool{Name: "get_channel", Description: "One notification channel; secrets show only as set or not.", Annotations: readOnly("Get a channel")}, "GET /api/v1/notifiers/{id}", settings,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/notifiers/{id}", in.ID)}, need(in.ID, "id")
			},
			func(_ idIn, out map[string]any) string { return fmt.Sprintf("%q.", nameOf(out, "channel")) }),
		define(&mcp.Tool{Name: "save_channel", Description: "Make a notification channel, or change one: only what is given changes, and secrets left out are kept.",
			Annotations: changes("Save a channel", true)}, []string{"POST /api/v1/notifiers", "PUT /api/v1/notifiers/{id}"}, settings,
			func(ctx context.Context, e *env, in channelIn) (reply[map[string]any], error) {
				out := map[string]any{}
				if in.ID == "" {
					body := map[string]any{"name": in.Name, "driver": in.Driver, "options": in.Options, "enabled": in.Enabled, "events": in.Events}
					if err := e.call(ctx, http.MethodPost, "/api/v1/notifiers", body, &out); err != nil {
						return reply[map[string]any]{}, err
					}
					return say(out, "Made the channel %q.", nameOf(out, "channel"))
				}
				var got struct {
					Channel struct {
						Name    string            `json:"name"`
						Driver  string            `json:"driver"`
						Options map[string]string `json:"options"`
						Enabled bool              `json:"enabled"`
						Events  []string          `json:"events"`
					} `json:"channel"`
				}
				if err := e.call(ctx, http.MethodGet, pathOf("/api/v1/notifiers/{id}", in.ID), nil, &got); err != nil {
					return reply[map[string]any]{}, err
				}
				c := got.Channel
				if in.Name != nil {
					c.Name = *in.Name
				}
				if in.Enabled != nil {
					c.Enabled = *in.Enabled
				}
				if in.Events != nil {
					c.Events = in.Events
				}
				if c.Options == nil {
					c.Options = map[string]string{}
				}
				for k, v := range in.Options {
					c.Options[k] = v
				}
				body := map[string]any{"name": c.Name, "driver": c.Driver, "options": c.Options, "enabled": c.Enabled, "events": c.Events}
				if err := e.call(ctx, http.MethodPut, pathOf("/api/v1/notifiers/{id}", in.ID), body, &out); err != nil {
					return reply[map[string]any]{}, err
				}
				return say(out, "Saved the channel %q.", nameOf(out, "channel"))
			}),
		simple(&mcp.Tool{Name: "delete_channel", Description: "Delete a notification channel.", Annotations: destroys("Delete a channel", true)}, "DELETE /api/v1/notifiers/{id}", settings,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/notifiers/{id}", in.ID)}, need(in.ID, "id")
			},
			func(idIn, map[string]any) string { return "Deleted the channel." }),
		simple(&mcp.Tool{Name: "test_channel", Description: "Send a test message on a channel, to check it is set up.", Annotations: changes("Test a channel", false)}, "POST /api/v1/notifiers/{id}/test", settings,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/notifiers/{id}/test", in.ID)}, need(in.ID, "id")
			},
			func(idIn, map[string]any) string { return "Sent a test message." }),
		simple(&mcp.Tool{Name: "list_deliveries", Description: "Recent notification deliveries, of one channel (channel_id) or all: what was announced where, " +
			"whether it went or why not, and for a webhook what its receiver answered.",
			Annotations: readOnly("Deliveries")}, "GET /api/v1/notifiers/deliveries", settings,
			func(in deliveriesIn) (request, error) {
				q := url.Values{}
				if in.Limit > 0 {
					q.Set("limit", strconv.Itoa(in.Limit))
				}
				if in.ChannelID != "" {
					q.Set("channel_id", in.ChannelID)
				}
				return request{path: "/api/v1/notifiers/deliveries", query: q}, nil
			},
			func(_ deliveriesIn, out map[string]any) string {
				return fmt.Sprintf("%d deliveries.", count(out, "deliveries"))
			}),
		simple(&mcp.Tool{Name: "retry_delivery", Description: "Send a failed delivery again, at once, once whatever made it fail is fixed. Its channel must be on.",
			Annotations: changes("Send a delivery again", false)}, "POST /api/v1/notifiers/deliveries/{id}/retry", settings,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/notifiers/deliveries/{id}/retry", in.ID)}, need(in.ID, "id")
			},
			func(idIn, map[string]any) string { return "Queued to be sent again." }),
		// Relays (docs/relays.md).
		simple(&mcp.Tool{Name: "list_relays", Description: "Relays: each one's name, whether it is paired, online or offline and since when, its version and address, " +
			"its allowlist, when its certificate expires, and whether it waits to pair or was revoked; and which transports are on.",
			Annotations: readOnly("List relays")}, "GET /api/v1/relays", settings,
			func(none) (request, error) { return request{path: "/api/v1/relays"}, nil },
			func(_ none, out map[string]any) string { return fmt.Sprintf("%d relays.", count(out, "relays")) }),
		simple(&mcp.Tool{Name: "add_relay", Description: "Add a relay by name (lowercase letters, digits and hyphens), and give it a code that pairs it once, " +
			"within the hour, with the command to run on the relay's machine.",
			Annotations: changes("Add a relay", false)}, "POST /api/v1/relays", settings,
			func(in struct {
				Name string `json:"name"`
			}) (request, error) {
				return request{path: "/api/v1/relays", body: map[string]any{"name": in.Name}}, need(in.Name, "name")
			},
			func(_ struct {
				Name string `json:"name"`
			}, out map[string]any) string {
				return fmt.Sprintf("Added %q; it pairs with code %v, within the hour.", nameOf(out, "relay"), out["code"])
			}),
		simple(&mcp.Tool{Name: "new_relay_code", Description: "Give a relay a new code to pair with, as to pair it again on a new machine or after the mesh root was rotated. " +
			"What it holds now works until the new code is used.",
			Annotations: changes("Give a relay a new code", false)}, "POST /api/v1/relays/{id}/code", settings,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/relays/{id}/code", in.ID)}, need(in.ID, "id")
			},
			func(_ idIn, out map[string]any) string {
				return fmt.Sprintf("%q pairs with code %v, within the hour.", nameOf(out, "relay"), out["code"])
			}),
		simple(&mcp.Tool{Name: "revoke_relay", Description: "Revoke a relay: its credential stops working, its connections close, and it can no longer renew its certificate. " +
			"A relay that never paired is removed.",
			Annotations: destroys("Revoke a relay", true)}, "DELETE /api/v1/relays/{id}", settings,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/relays/{id}", in.ID)}, need(in.ID, "id")
			},
			func(_ idIn, out map[string]any) string { return fmt.Sprintf("Revoked %q.", nameOf(out, "relay")) }),
		// Machines (docs/machines.md): paired once, then given jobs.
		simple(&mcp.Tool{Name: "list_machines", Description: "Machines paired with this BAM! to do jobs for it: each one's name, whether it is paired or waits to, " +
			"the jobs it holds (relay; kiosk, with the roles that decide what it may do), when it was last heard from, its version and address, and whether it was revoked; and whether the relay job can be given here.",
			Annotations: readOnly("List machines")}, "GET /api/v1/machines", settings,
			func(none) (request, error) { return request{path: "/api/v1/machines"}, nil },
			func(_ none, out map[string]any) string { return fmt.Sprintf("%d machines.", count(out, "machines")) }),
		simple(&mcp.Tool{Name: "add_machine", Description: "Add a machine by name (lowercase letters, digits and hyphens), with the jobs it is given, and give it a code that pairs it once, " +
			"within the hour, with the command to run on the machine: bam join. A machine with no job is paired and can do nothing until given one.",
			Annotations: changes("Add a machine", false)}, "POST /api/v1/machines", settings,
			func(in machineIn) (request, error) {
				return request{path: "/api/v1/machines", body: map[string]any{"name": in.Name, "jobs": map[string]any{"relay": in.Relay}}}, need(in.Name, "name")
			},
			func(_ machineIn, out map[string]any) string {
				return fmt.Sprintf("Added %q; it pairs with code %v, within the hour.", nameOf(out, "machine"), out["code"])
			}),
		simple(&mcp.Tool{Name: "new_machine_code", Description: "Give a machine a new code to pair with, as to pair it again after its disk was replaced. " +
			"What it holds now works until the new code is used.",
			Annotations: changes("Give a machine a new code", false)}, "POST /api/v1/machines/{id}/code", settings,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/machines/{id}/code", in.ID)}, need(in.ID, "id")
			},
			func(_ idIn, out map[string]any) string {
				return fmt.Sprintf("%q pairs with code %v, within the hour.", nameOf(out, "machine"), out["code"])
			}),
		simple(&mcp.Tool{Name: "set_machine_jobs", Description: "Give a machine a job, or take one away, apart from pairing: relay lets it reach printers and devices on its own network for this BAM!. " +
			"A job not named is left as it is. A machine whose relay job is taken away stops being a relay at once, and stays paired. " +
			"take_kiosk takes the kiosk job away: the machine may run nothing at once. Giving the kiosk job is a signed-in person's alone, under Admin, as making an API token is: it holds roles and acts by itself.",
			Annotations: changes("Change a machine's jobs", true)}, "PUT /api/v1/machines/{id}/jobs", settings,
			func(in machineJobsIn) (request, error) {
				body := map[string]any{}
				if in.Relay != nil {
					body["relay"] = *in.Relay
				}
				if in.TakeKiosk {
					body["kiosk"] = nil
				}
				return request{path: pathOf("/api/v1/machines/{id}/jobs", in.ID), body: body}, need(in.ID, "id")
			},
			func(_ machineJobsIn, out map[string]any) string {
				return fmt.Sprintf("Changed the jobs of %q.", nameOf(out, "machine"))
			}),
		simple(&mcp.Tool{Name: "revoke_machine", Description: "Revoke a machine, ending every job it has: its credential stops working at once. " +
			"One that was a relay keeps its name until its certificate expires; one that never paired is removed.",
			Annotations: destroys("Revoke a machine", true)}, "DELETE /api/v1/machines/{id}", settings,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/machines/{id}", in.ID)}, need(in.ID, "id")
			},
			func(_ idIn, out map[string]any) string { return fmt.Sprintf("Revoked %q.", nameOf(out, "machine")) }),
	}
}

// machineIn adds a machine; machineJobsIn changes one's jobs.
type machineIn struct {
	Name  string `json:"name" jsonschema:"lowercase letters, digits and hyphens"`
	Relay bool   `json:"relay,omitempty" jsonschema:"give it the relay job as it is added"`
}

type machineJobsIn struct {
	ID    string `json:"id" jsonschema:"the machine's ID, from list_machines"`
	Relay *bool  `json:"relay,omitempty" jsonschema:"true to give it the relay job, false to take it away"`
	// TakeKiosk takes the kiosk job away. There is no giving it here.
	TakeKiosk bool `json:"take_kiosk,omitempty" jsonschema:"true to take the kiosk job away"`
}

func incomingTools() []tool {
	settings := []string{rbac.PermSettingsManage}
	return []tool{
		define(&mcp.Tool{Name: "list_incoming_hooks", Description: "The incoming hooks: URLs that let something outside BAM! (a button, Home Assistant, a form, a scale) " +
			"trigger a hook, record a use or restock, set fields or run a flow, as roles narrowed to scopes. With id, one. Secrets never show.",
			Annotations: readOnly("List incoming hooks")}, []string{"GET /api/v1/incoming", "GET /api/v1/incoming/{id}"}, settings,
			func(ctx context.Context, e *env, in struct {
				ID string `json:"id,omitempty" jsonschema:"one incoming hook; empty for all"`
			}) (reply[map[string]any], error) {
				out := map[string]any{}
				if in.ID != "" {
					if err := e.call(ctx, http.MethodGet, pathOf("/api/v1/incoming/{id}", in.ID), nil, &out); err != nil {
						return reply[map[string]any]{}, err
					}
					return say(out, "%q.", nameOf(out, "incoming_hook"))
				}
				if err := e.call(ctx, http.MethodGet, "/api/v1/incoming", nil, &out); err != nil {
					return reply[map[string]any]{}, err
				}
				return say(out, "%d incoming hooks.", count(out, "incoming_hooks"))
			}),
		simple(&mcp.Tool{Name: "delete_incoming_hook", Description: "Delete an incoming hook; its URL stops working at once.", Annotations: destroys("Delete an incoming hook", true)},
			"DELETE /api/v1/incoming/{id}", settings,
			func(in idIn) (request, error) {
				return request{path: pathOf("/api/v1/incoming/{id}", in.ID)}, need(in.ID, "id")
			},
			func(idIn, map[string]any) string { return "Deleted the incoming hook." }),
	}
}

// deliveriesIn narrows the delivery log.
type deliveriesIn struct {
	ChannelID string `json:"channel_id,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}

// mergePersonIn merges a person without an account into another.
type mergePersonIn struct {
	ID   string `json:"id" jsonschema:"the person without an account, by user ID"`
	Into string `json:"into" jsonschema:"the person to merge them into, by user ID"`
}
