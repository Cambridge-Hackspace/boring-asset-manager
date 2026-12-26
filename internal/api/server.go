package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/auth"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/config"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/email"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/filestore"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/idp"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/isolex"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/mcpserver"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/printers"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/relay"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/webui"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/wordnet"
)

// Version is the version of this build: a release's tag, such as v1.2.0, or
// what git describe says of the commit it was built from. Release builds set
// it with -ldflags "-X" (tools/release/build.sh); other builds say "dev".
var Version = "dev"

// Server wraps the HTTP server and dependencies.
type Server struct {
	cfg   *config.Config
	store *store.Store
	// blobs holds uploaded files (docs/configuration.md); images and photos are kinds
	// of them.
	blobs  filestore.Blobs
	images *filestore.Images
	photos *filestore.Images
	// staging keeps archives uploaded through the web (#141), and
	// uploadLocks takes their parts one at a time.
	staging     filestore.Staging
	uploadLocks uploadLocks
	// backupJobs are the checks and replaces of backups under way (#142).
	backupJobs backupJobs
	// exports are packages posted to download (#144).
	exports   exportsPending
	transport printers.Transport
	// mailer sends email (docs/notifications.md); nil when [email] is not
	// set up.
	mailer *email.Sender
	// sendMail sends an email about someone's own account
	// (docs/access.md#account-emails); nil when email is not set up. Tests
	// replace it to read what is sent.
	sendMail func(email.Message)
	spool    *spooler
	lasers   *laserState
	presses  *pressLimiter
	// bedPhotos are lasers' latest photos of their beds (laser_camera.go).
	bedPhotos *laserPhotos
	// incoming keeps each incoming hook to its requests a minute.
	incoming   *incomingLimiter
	live       *liveHub
	sample     sampleCache
	appIcons   appIconCache
	httpServer *http.Server
	// routes are every API route, for the test that MCP reaches each (#33).
	routes []string
	// registrations limits OAuth clients registering (docs/mcp.md).
	registrations registrations
	// icons compiles icon sources (docs/icons.md).
	icons iconCompiler
	// iconsDirty is signalled after every change made through the API,
	// for RunIcons to build the icons again if their inputs changed:
	// those with params bound to asset fields follow the assets' values.
	iconsDirty chan struct{}
	// built is the current icon build's IR, parsed, for scenes.
	built builtIcons
	// sealer seals second factors' secrets with [auth] secret_key; without
	// a key it refuses, and two-factor sign-in cannot be set up.
	sealer *auth.Sealer
	// relays is this server's end of the relay bus (docs/relays.md); nil
	// when [relay] turns both transports off.
	relays *relay.Bus
	// relayPoke has RunRelays look at the mesh root and the relays at
	// once, as after the root is made or rotated.
	relayPoke chan struct{}
	// turns lets one turn at a time run in each conversation with the
	// assistant (docs/assistant.md).
	turns turnLocks
	// thesaurus is the WordNet database terms are seeded from, and
	// fetchThesaurus downloads it (wordnet.go); tests set both, and
	// otherwise they are WordNet 3.1 and an HTTP GET.
	thesaurus      wordnet.Source
	fetchThesaurus func(ctx context.Context, url string) (io.ReadCloser, error)
}

// NewServer initializes a new Server with route registration and middleware chaining.
func NewServer(cfg *config.Config, st *store.Store) *Server {
	mux := http.NewServeMux()

	s := &Server{
		cfg:        cfg,
		store:      st,
		mailer:     email.New(cfg.Email),
		spool:      newSpooler(),
		lasers:     newLaserState(),
		bedPhotos:  &laserPhotos{},
		presses:    newPressLimiter(),
		incoming:   newIncomingLimiter(),
		live:       newLiveHub(),
		icons:      isolex.Default(),
		iconsDirty: make(chan struct{}, 1),
		relayPoke:  make(chan struct{}, 1),
	}
	if s.mailer != nil {
		s.sendMail = s.sendAccountMail
	}
	s.relays = s.newRelayBus()
	// Printers may be reached through a relay (docs/relays.md).
	local := printers.NewDispatcher(cfg.Printers.Devices)
	local.AllowedBluetooth = cfg.Printers.Bluetooth
	// The test laser, only where a test turned it on (docs/printing.md#lasers).
	if cfg.Printers.TestLaser {
		printers.RegisterTestLaser()
	}
	s.transport = &printTransport{s: s, local: local}
	// The configuration was checked as it loaded, so its key reads.
	key, _ := cfg.Auth.Key()
	s.sealer, _ = auth.NewSealer(key)
	idp.Register(&idp.OIDC{})
	idp.Register(&idp.OAuth2{})
	idp.Register(&idp.SAML{})
	// The test protocol, and a test OpenID Connect provider beside BAM!,
	// only where a test turned them on (docs/access.md).
	var testOIDC http.Handler
	if cfg.Auth.TestProtocol {
		idp.Register(idp.TestProtocol{})
		if base := strings.TrimSuffix(cfg.Server.BaseURL, "/"); base != "" {
			testOIDC = http.StripPrefix("/test-oidc", idp.NewTestOIDCProvider(base+"/test-oidc", TestOIDCClientID, TestOIDCClientSecret))
		}
	}
	// A provider in the configuration that cannot be set up is said, and
	// the rest of BAM! still serves.
	if err := s.syncConfigProviders(); err != nil {
		log.Printf("identity providers from the configuration: %v", err)
	}
	// The settings were checked as they loaded, so the store opens; one
	// that does not reach, or cannot be written, is found by CheckStorage.
	blobs, err := filestore.Open(cfg.Storage)
	if err != nil {
		panic(err)
	}
	s.blobs = blobs
	s.images, s.photos = filestore.NewImages(blobs), filestore.NewPhotos(blobs)
	s.staging = filestore.OpenStaging(cfg.Storage, blobs)
	handle := func(pattern string, h http.Handler) {
		s.routes = append(s.routes, pattern)
		if !strings.HasPrefix(pattern, "GET ") {
			h = s.markingIcons(h)
		}
		mux.Handle(pattern, h)
	}
	handleFunc := func(pattern string, h http.HandlerFunc) { handle(pattern, h) }

	// Unauthenticated public endpoints
	handleFunc("GET /healthz", s.handleHealthz)
	handleFunc("GET /readyz", s.handleReadyz)
	handleFunc("GET /api/v1/info", s.handleInfo)
	handleFunc("POST /api/v1/auth/login", s.handleLogin)
	handleFunc("POST /api/v1/auth/login/factor", s.handleLoginFactor)
	handleFunc("GET /api/v1/auth/login/factor", s.handleLoginFactorKinds)
	handleFunc("POST /api/v1/auth/login/factor/passkey", s.handleLoginPasskeyOptions)
	handleFunc("POST /api/v1/auth/login/local", s.handleLoginLocal)
	// Account emails (docs/access.md#account-emails): links that work once.
	handleFunc("POST /api/v1/auth/login/factor/recover", s.handleRequestFactorRecovery)
	handleFunc("GET /api/v1/auth/factor-recovery", s.handleGetFactorRecovery)
	handleFunc("POST /api/v1/auth/factor-recovery", s.handleRecoverFactor)
	handleFunc("POST /api/v1/auth/password-reset", s.handleRequestPasswordReset)
	handleFunc("GET /api/v1/auth/password-reset", s.handleGetPasswordReset)
	handleFunc("POST /api/v1/auth/password-reset/confirm", s.handleResetPassword)
	handleFunc("GET /api/v1/auth/invite", s.handleGetInvitation)
	handleFunc("POST /api/v1/auth/invite", s.handleAcceptInvitation)
	// Identity providers (docs/access.md#signing-in-with-an-identity-provider).
	handleFunc("GET /api/v1/auth/providers/public", s.handlePublicProviders)
	handleFunc("GET /api/v1/auth/providers/{key}/start", s.handleProviderStart)
	handleFunc("GET /auth/saml/{key}/metadata", s.handleSAMLMetadata)
	handleFunc("GET /api/v1/auth/providers/{key}/callback", s.handleProviderCallback)
	handleFunc("POST /api/v1/auth/providers/{key}/callback", s.handleProviderCallback)
	handle("GET /api/v1/auth/providers", manageSignIn(http.HandlerFunc(s.handleListProviders)))
	handle("POST /api/v1/auth/providers", manageSignIn(http.HandlerFunc(s.handleCreateProvider)))
	handle("PUT /api/v1/auth/providers/{id}", manageSignIn(http.HandlerFunc(s.handleUpdateProvider)))
	handle("DELETE /api/v1/auth/providers/{id}", manageSignIn(http.HandlerFunc(s.handleDeleteProvider)))
	handle("PUT /api/v1/auth/settings", manageSignIn(http.HandlerFunc(s.handleSetSignInSettings)))
	handle("GET /api/v1/auth/me/identities", RequirePerson(http.HandlerFunc(s.handleListOwnIdentities)))
	handle("DELETE /api/v1/auth/me/identities/{identity}", RequireAuth(http.HandlerFunc(s.handleUnlinkOwnIdentity)))

	// Signed-out visitors hold the public role's permissions on the routes
	// wrapped in OpenToPublic only: one asset's page, never the catalog.

	// Authenticated session endpoints
	handle("POST /api/v1/auth/logout", RequireAuth(http.HandlerFunc(s.handleLogout)))
	handleFunc("GET /api/v1/auth/me", s.handleAuthMe)
	handle("PUT /api/v1/auth/name", RequirePerson(http.HandlerFunc(s.handleSetOwnName)))
	handle("PUT /api/v1/auth/theme", RequirePerson(http.HandlerFunc(s.handleSetOwnTheme)))
	handle("PUT /api/v1/auth/email", RequirePerson(http.HandlerFunc(s.handleSetOwnEmailNotifications)))
	handle("PUT /api/v1/auth/loan-reminders", RequirePerson(http.HandlerFunc(s.handleSetOwnLoanReminders)))
	handle("PUT /api/v1/auth/mention-emails", RequirePerson(http.HandlerFunc(s.handleSetOwnMentionEmails)))
	handle("PUT /api/v1/auth/search-direct", RequirePerson(http.HandlerFunc(s.handleSetOwnSearchDirect)))
	// Favorites, each person's own (docs/favorites.md).
	handle("GET /api/v1/auth/me/favorites", RequirePerson(http.HandlerFunc(s.handleListFavorites)))
	handle("PUT /api/v1/auth/me/favorites/{kind}/{id}", RequirePerson(http.HandlerFunc(s.handleAddFavorite)))
	handle("DELETE /api/v1/auth/me/favorites/{kind}/{id}", RequirePerson(http.HandlerFunc(s.handleRemoveFavorite)))
	// Personal tokens, for assistants (docs/access.md): made, listed and revoked
	// by their own user, from a signed-in session.
	// A personal token lists and revokes its user's too (#43), but only a
	// session makes them.
	handle("GET /api/v1/auth/tokens", RequirePerson(http.HandlerFunc(s.handleListOwnTokens)))
	handle("POST /api/v1/auth/tokens", RequireAuth(http.HandlerFunc(s.handleCreateOwnToken)))
	handle("DELETE /api/v1/auth/tokens/{id}", RequirePerson(http.HandlerFunc(s.handleRevokeOwnToken)))
	handle("PUT /api/v1/auth/password", RequireAuth(http.HandlerFunc(s.handleChangePassword)))
	handle("GET /api/v1/auth/me/factors", RequirePerson(http.HandlerFunc(s.handleListOwnFactors)))
	handle("POST /api/v1/auth/me/factors/totp", RequireAuth(http.HandlerFunc(s.handleStartTOTP)))
	handle("POST /api/v1/auth/me/factors/totp/confirm", RequireAuth(http.HandlerFunc(s.handleConfirmTOTP)))
	handle("POST /api/v1/auth/me/factors/passkey", RequireAuth(http.HandlerFunc(s.handleStartPasskey)))
	handle("POST /api/v1/auth/me/factors/passkey/confirm", RequireAuth(http.HandlerFunc(s.handleConfirmPasskey)))
	handle("POST /api/v1/auth/me/factors/passkey/challenge", RequireAuth(http.HandlerFunc(s.handlePasskeyConfirmOptions)))
	handle("DELETE /api/v1/auth/me/factors/{id}", RequireAuth(http.HandlerFunc(s.handleDeleteOwnFactor)))
	handle("POST /api/v1/auth/me/factors/recovery", RequireAuth(http.HandlerFunc(s.handleRegenerateRecoveryCodes)))

	// User administration endpoints (requires users.manage)
	handle("GET /api/v1/users", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleListUsers)))
	handle("POST /api/v1/users", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleCreateUser)))
	handle("POST /api/v1/users/{id}/invite", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleInviteUser)))
	handle("PATCH /api/v1/users/{id}/status", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleUpdateUserStatus)))
	handle("DELETE /api/v1/users/{id}", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleDeleteUser)))
	handle("PUT /api/v1/users/{id}/name", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleSetUserName)))
	handle("PUT /api/v1/users/{id}/password", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleSetUserPassword)))
	handle("DELETE /api/v1/users/{id}/sign-in-delay", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleClearSignInDelay)))
	handle("DELETE /api/v1/users/{id}/factors", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleResetUserFactors)))
	handle("GET /api/v1/users/{id}/identities", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleListUserIdentities)))
	handle("POST /api/v1/users/{id}/identities", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleLinkUserIdentity)))
	handle("DELETE /api/v1/users/{id}/identities/{identity}", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleUnlinkUserIdentity)))
	handle("PUT /api/v1/users/{id}/roles", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleSetUserRoles)))
	handle("POST /api/v1/users/{id}/merge", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleMergePerson)))
	// People for person fields (docs/data-model.md#person-fields): those a
	// field may be set to, to those who see who, and adding someone without
	// an account, with people.add.
	handle("GET /api/v1/people/choices", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleChoosePeople)))
	handle("POST /api/v1/people", RequireAnyPermission(rbac.PermPeopleAdd, rbac.PermUsersManage)(http.HandlerFunc(s.handleAddPerson)))
	handle("GET /api/v1/roles", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleListRoles)))
	handle("POST /api/v1/roles", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleCreateRole)))
	handle("PUT /api/v1/roles/{id}", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleUpdateRole)))
	handle("PUT /api/v1/roles/{id}/two-factor", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleSetRoleTwoFactor)))
	handle("DELETE /api/v1/roles/{id}", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleDeleteRole)))
	// What a holder can do, where, and why (docs/access.md#effective-access).
	handle("GET /api/v1/access/{kind}/{id}", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleAccess)))
	handle("POST /api/v1/access/preview", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleAccessPreview)))
	handle("GET /api/v1/access/warnings", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleAccessWarnings)))

	// Archives uploaded in parts, resumably (docs/backups.md, #141), for
	// replacing an instance with a backup.
	manageSettings := RequirePermission(rbac.PermSettingsManage)
	handle("POST /api/v1/uploads", manageSettings(http.HandlerFunc(s.handleCreateUpload)))
	handle("GET /api/v1/uploads/{id}", manageSettings(http.HandlerFunc(s.handleGetUpload)))
	handle("PUT /api/v1/uploads/{id}", manageSettings(http.HandlerFunc(s.handlePutUploadPart)))
	handle("DELETE /api/v1/uploads/{id}", manageSettings(http.HandlerFunc(s.handleDeleteUpload)))
	handle("GET /api/v1/uploads/{id}/content", manageSettings(http.HandlerFunc(s.handleUploadContent)))
	// Backups from the web, and replacing the instance with one (#142):
	// people's and settings' managers both.
	manageBackups := func(h http.HandlerFunc) http.Handler {
		return RequirePermission(rbac.PermUsersManage)(RequirePermission(rbac.PermSettingsManage)(h))
	}
	handle("GET /api/v1/backup", manageBackups(s.handleDownloadBackup))
	handle("POST /api/v1/backup/check", manageBackups(s.handleCheckBackup))
	handle("POST /api/v1/backup/replace", manageBackups(s.handleReplaceBackup))
	handle("GET /api/v1/backup/jobs/{id}", manageBackups(s.handleBackupJob))
	// Packages (#144): what is packaged is what the requester may read.
	readAssets := RequirePermission(rbac.PermAssetsRead)
	handle("POST /api/v1/exports/plan", readAssets(http.HandlerFunc(s.handleExportPlan)))
	handle("POST /api/v1/exports", readAssets(http.HandlerFunc(s.handleCreateExport)))
	handle("GET /api/v1/exports/{id}", readAssets(http.HandlerFunc(s.handleDownloadExport)))
	// Importing one (#145), uploaded as backups are: what it needs beyond
	// is checked against what it holds.
	handle("POST /api/v1/import/check", manageSettings(http.HandlerFunc(s.handleCheckPackageImport)))
	handle("POST /api/v1/import", manageSettings(http.HandlerFunc(s.handlePackageImport)))
	handle("GET /api/v1/import/jobs/{id}", manageSettings(http.HandlerFunc(s.handleBackupJob)))

	// Scopes (docs/access.md): who may see and change assets is users.manage's
	// to decide; category managers read them to see what labels are there.
	// Vendor managers read them to put vendors in them (docs/vendors.md).
	seeScopes := RequireAnyPermission(rbac.PermUsersManage, rbac.PermCategoriesManage, rbac.PermVendorsManage)
	handle("GET /api/v1/scopes", seeScopes(http.HandlerFunc(s.handleListScopes)))
	handle("POST /api/v1/scopes", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleSaveScope)))
	handle("PUT /api/v1/scopes/{id}", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleSaveScope)))
	handle("DELETE /api/v1/scopes/{id}", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleDeleteScope)))
	// What a scope covers and who holds what in it (docs/access.md#a-scope-s-page).
	handle("GET /api/v1/scopes/{id}", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleScopeDetail)))
	handle("PUT /api/v1/scopes/{id}/categories", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleSetScopeCategories)))
	handle("GET /api/v1/categories/{id}/scopes", seeScopes(http.HandlerFunc(s.handleCategoryScopes)))
	handle("PUT /api/v1/categories/{id}/scopes", RequirePermission(rbac.PermUsersManage)(http.HandlerFunc(s.handleSetCategoryScopes)))

	// API tokens: made only from a signed-in session, never by a token, so
	// a token cannot leave itself a way back in; listed and revoked by
	// anyone holding users.manage, tokens too (#43).
	manageTokens := func(h http.HandlerFunc) http.Handler { return RequireAuth(RequirePermission(rbac.PermUsersManage)(h)) }
	seeTokens := func(h http.HandlerFunc) http.Handler { return RequirePermission(rbac.PermUsersManage)(h) }
	handle("GET /api/v1/tokens", seeTokens(s.handleListTokens))
	handle("POST /api/v1/tokens", manageTokens(s.handleCreateToken))
	handle("DELETE /api/v1/tokens/{id}", seeTokens(s.handleRevokeToken))
	handle("GET /api/v1/tokens/connections", seeTokens(s.handleLiveConnections))

	// Related terms, which search expands through (docs/data-model.md#related-terms)
	readTerms := RequirePermission(rbac.PermAssetsRead)
	manageTerms := RequirePermission(rbac.PermTermsManage)
	handle("GET /api/v1/terms", readTerms(http.HandlerFunc(s.handleListTerms)))
	handle("GET /api/v1/terms/expand", readTerms(http.HandlerFunc(s.handleExpandTerms)))
	handle("POST /api/v1/terms", manageTerms(http.HandlerFunc(s.handleCreateTerm)))
	handle("GET /api/v1/terms/{id}", readTerms(http.HandlerFunc(s.handleGetTerm)))
	handle("PUT /api/v1/terms/{id}", manageTerms(http.HandlerFunc(s.handleUpdateTerm)))
	handle("DELETE /api/v1/terms/{id}", manageTerms(http.HandlerFunc(s.handleDeleteTerm)))
	handle("PUT /api/v1/terms/{id}/links/{relation}/{other}", manageTerms(http.HandlerFunc(s.handleLinkTerms)))
	handle("DELETE /api/v1/terms/{id}/links/{relation}/{other}", manageTerms(http.HandlerFunc(s.handleUnlinkTerms)))
	handle("POST /api/v1/terms/imports", manageTerms(http.HandlerFunc(s.handleImportTerms)))
	handle("DELETE /api/v1/terms/imports/{id}", manageTerms(http.HandlerFunc(s.handleDeleteTermImport)))
	// Seeding them from WordNet (docs/data-model.md#seeding-from-wordnet);
	// where it is downloaded from is an instance setting.
	handle("GET /api/v1/terms/wordnet", manageTerms(http.HandlerFunc(s.handleWordNetStatus)))
	handle("PUT /api/v1/terms/wordnet", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetWordNetSource)))
	handle("PUT /api/v1/terms/wordnet/file", manageTerms(http.HandlerFunc(s.handleUploadWordNet)))
	handle("POST /api/v1/terms/wordnet/seed", manageTerms(http.HandlerFunc(s.handleSeedWordNet)))

	// Field Corpus endpoints
	handle("GET /api/v1/fields", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListFields)))
	handle("POST /api/v1/fields", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleCreateField)))
	handle("GET /api/v1/fields/{id}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetField)))
	handle("PUT /api/v1/fields/{id}", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleUpdateField)))
	handle("DELETE /api/v1/fields/{id}", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleDeleteField)))

	// Category Hierarchy & Field Inheritance endpoints
	handle("GET /api/v1/categories", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListCategories)))
	handle("POST /api/v1/categories", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleCreateCategory)))
	handle("POST /api/v1/categories/{id}/clone", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleCloneCategory)))
	handle("GET /api/v1/categories/{id}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetCategory)))
	handle("PUT /api/v1/categories/{id}", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleUpdateCategory)))
	handle("DELETE /api/v1/categories/{id}", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleDeleteCategory)))
	handle("GET /api/v1/categories/{id}/attachments", RequirePermission(rbac.PermAssetsRead)(s.handleListAttachments(models.OwnerCategory)))
	handle("POST /api/v1/categories/{id}/attachments", RequirePermission(rbac.PermCategoriesManage)(s.handleAddAttachment(models.OwnerCategory)))
	handle("PUT /api/v1/categories/{id}/attachments", RequirePermission(rbac.PermCategoriesManage)(s.handleReorderAttachments(models.OwnerCategory)))
	handle("GET /api/v1/categories/{id}/attachments/{attachment_id}", RequirePermission(rbac.PermAssetsRead)(s.handleGetAttachment(models.OwnerCategory)))
	handle("PUT /api/v1/categories/{id}/attachments/{attachment_id}", RequirePermission(rbac.PermCategoriesManage)(s.handleUpdateAttachment(models.OwnerCategory)))
	handle("DELETE /api/v1/categories/{id}/attachments/{attachment_id}", RequirePermission(rbac.PermCategoriesManage)(s.handleRemoveAttachment(models.OwnerCategory)))
	handle("PUT /api/v1/categories/{id}/vendors", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSetCategoryVendors)))
	handle("PUT /api/v1/categories/{id}/links", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSetCategoryLinks)))
	handle("PUT /api/v1/categories/{id}/review", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSetCategoryReview)))
	// Vendors (docs/vendors.md): seen by those who read assets in their
	// scopes, and changed with vendors.manage there, which each handler
	// checks.
	manageVendors := RequirePermission(rbac.PermVendorsManage)
	handle("GET /api/v1/vendors", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListVendors)))
	handle("POST /api/v1/vendors", manageVendors(http.HandlerFunc(s.handleCreateVendor)))
	handle("GET /api/v1/vendors/{id}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetVendor)))
	handle("PUT /api/v1/vendors/{id}", manageVendors(http.HandlerFunc(s.handleUpdateVendor)))
	handle("DELETE /api/v1/vendors/{id}", manageVendors(http.HandlerFunc(s.handleDeleteVendor)))
	handle("GET /api/v1/vendors/{id}/history", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleVendorHistory)))
	handle("GET /api/v1/vendors/{id}/attachments", RequirePermission(rbac.PermAssetsRead)(s.handleListAttachments(models.OwnerVendor)))
	handle("POST /api/v1/vendors/{id}/attachments", manageVendors(s.handleAddAttachment(models.OwnerVendor)))
	handle("PUT /api/v1/vendors/{id}/attachments", manageVendors(s.handleReorderAttachments(models.OwnerVendor)))
	handle("GET /api/v1/vendors/{id}/attachments/{attachment_id}", RequirePermission(rbac.PermAssetsRead)(s.handleGetAttachment(models.OwnerVendor)))
	handle("PUT /api/v1/vendors/{id}/attachments/{attachment_id}", manageVendors(s.handleUpdateAttachment(models.OwnerVendor)))
	handle("DELETE /api/v1/vendors/{id}/attachments/{attachment_id}", manageVendors(s.handleRemoveAttachment(models.OwnerVendor)))
	// Contracts (docs/contracts.md): seen by those who see their vendors, and
	// changed with vendors.manage in the vendors' scopes, which each handler
	// checks.
	handle("GET /api/v1/contracts", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListContracts)))
	handle("POST /api/v1/contracts", manageVendors(http.HandlerFunc(s.handleCreateContract)))
	handle("GET /api/v1/contracts/{id}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetContract)))
	handle("PUT /api/v1/contracts/{id}", manageVendors(http.HandlerFunc(s.handleUpdateContract)))
	handle("DELETE /api/v1/contracts/{id}", manageVendors(http.HandlerFunc(s.handleDeleteContract)))
	handle("GET /api/v1/contracts/{id}/history", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleContractHistory)))
	handle("GET /api/v1/contracts/{id}/attachments", RequirePermission(rbac.PermAssetsRead)(s.handleListAttachments(models.OwnerContract)))
	handle("POST /api/v1/contracts/{id}/attachments", manageVendors(s.handleAddAttachment(models.OwnerContract)))
	handle("PUT /api/v1/contracts/{id}/attachments", manageVendors(s.handleReorderAttachments(models.OwnerContract)))
	handle("GET /api/v1/contracts/{id}/attachments/{attachment_id}", RequirePermission(rbac.PermAssetsRead)(s.handleGetAttachment(models.OwnerContract)))
	handle("PUT /api/v1/contracts/{id}/attachments/{attachment_id}", manageVendors(s.handleUpdateAttachment(models.OwnerContract)))
	handle("DELETE /api/v1/contracts/{id}/attachments/{attachment_id}", manageVendors(s.handleRemoveAttachment(models.OwnerContract)))
	// Purchase orders (docs/purchase-orders.md): seen by those who see their
	// vendors, and changed with vendors.manage in the vendors' scopes;
	// received with what each line's change needs. Each handler checks.
	handle("GET /api/v1/purchase-orders", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListOrders)))
	handle("POST /api/v1/purchase-orders", manageVendors(http.HandlerFunc(s.handleCreateOrder)))
	handle("GET /api/v1/purchase-orders/suggestions", manageVendors(http.HandlerFunc(s.handleOrderSuggestions)))
	handle("GET /api/v1/purchase-orders/{id}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetOrder)))
	handle("PUT /api/v1/purchase-orders/{id}", manageVendors(http.HandlerFunc(s.handleUpdateOrder)))
	handle("DELETE /api/v1/purchase-orders/{id}", manageVendors(http.HandlerFunc(s.handleDeleteOrder)))
	handle("POST /api/v1/purchase-orders/{id}/place", manageVendors(http.HandlerFunc(s.handlePlaceOrder)))
	handle("POST /api/v1/purchase-orders/{id}/cancel", manageVendors(http.HandlerFunc(s.handleCancelOrder)))
	handle("POST /api/v1/purchase-orders/{id}/receive", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleReceiveOrder)))
	handle("GET /api/v1/purchase-orders/{id}/history", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleOrderHistory)))
	handle("GET /api/v1/purchase-orders/{id}/export.pdf", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleOrderPDF)))
	handle("GET /api/v1/purchase-orders/{id}/attachments", RequirePermission(rbac.PermAssetsRead)(s.handleListAttachments(models.OwnerOrder)))
	handle("POST /api/v1/purchase-orders/{id}/attachments", manageVendors(s.handleAddAttachment(models.OwnerOrder)))
	handle("PUT /api/v1/purchase-orders/{id}/attachments", manageVendors(s.handleReorderAttachments(models.OwnerOrder)))
	handle("GET /api/v1/purchase-orders/{id}/attachments/{attachment_id}", RequirePermission(rbac.PermAssetsRead)(s.handleGetAttachment(models.OwnerOrder)))
	handle("PUT /api/v1/purchase-orders/{id}/attachments/{attachment_id}", manageVendors(s.handleUpdateAttachment(models.OwnerOrder)))
	handle("DELETE /api/v1/purchase-orders/{id}/attachments/{attachment_id}", manageVendors(s.handleRemoveAttachment(models.OwnerOrder)))
	// Catalogs (docs/vendors.md#catalogs): what each vendor sells, seen as
	// the vendor and what each entry is for are, and changed with
	// vendors.manage for the vendor, which each handler checks.
	handle("GET /api/v1/vendors/{id}/catalog.csv", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleExportCatalog)))
	handle("POST /api/v1/vendors/{id}/catalog.csv", manageVendors(http.HandlerFunc(s.handleImportCatalog)))
	handle("GET /api/v1/catalog", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListCatalog)))
	handle("POST /api/v1/catalog", manageVendors(http.HandlerFunc(s.handleCreateCatalogEntry)))
	handle("GET /api/v1/catalog/{id}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetCatalogEntry)))
	handle("PUT /api/v1/catalog/{id}", manageVendors(http.HandlerFunc(s.handleUpdateCatalogEntry)))
	handle("DELETE /api/v1/catalog/{id}", manageVendors(http.HandlerFunc(s.handleDeleteCatalogEntry)))
	// Icons (docs/icons.md): reading with assets.read; a category's own icon
	// with categories.manage, and what every icon is drawn with, the
	// library, palette and settings, with icons.manage.
	handle("GET /api/v1/icons", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleIcons)))
	handle("GET /api/v1/icons/ir", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleIconIR)))
	handle("GET /api/v1/icons/image", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleIconImage)))
	handle("GET /api/v1/icons/palette", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleIconPalette)))
	handle("PUT /api/v1/icons/palette", RequirePermission(rbac.PermIconsManage)(http.HandlerFunc(s.handleSetIconPalette)))
	handle("GET /api/v1/icons/settings", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleIconSettings)))
	handle("PUT /api/v1/icons/settings", RequirePermission(rbac.PermIconsManage)(http.HandlerFunc(s.handleSetIconSettings)))
	handle("GET /api/v1/icons/states", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleIconStates)))
	handle("PUT /api/v1/icons/states", RequirePermission(rbac.PermIconsManage)(http.HandlerFunc(s.handleSetIconStates)))
	handle("GET /api/v1/category-icons", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListCategoryIcons)))
	handle("GET /api/v1/categories/{id}/icon", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetCategoryIcon)))
	handle("PUT /api/v1/categories/{id}/icon", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSaveCategoryIcon)))
	handle("POST /api/v1/categories/{id}/icon/check", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleCheckCategoryIcon)))
	handle("POST /api/v1/categories/{id}/icon/rename", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleRenameCategoryIcon)))
	handle("DELETE /api/v1/categories/{id}/icon", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleDeleteCategoryIcon)))
	handle("DELETE /api/v1/categories/{id}/icon/draft", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleDiscardCategoryIconDraft)))
	handle("GET /api/v1/categories/{id}/icon/revisions", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleCategoryIconRevisions)))
	handle("GET /api/v1/categories/{id}/icon/params", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleCategoryIconParams)))
	handle("PUT /api/v1/categories/{id}/icon/params", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSetCategoryIconParams)))
	handle("GET /api/v1/icons/export", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleExportIcons)))
	handle("POST /api/v1/icon-library/import", RequirePermission(rbac.PermIconsManage)(http.HandlerFunc(s.handleImportIcons)))
	handle("GET /api/v1/icon-library", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListIconLibrary)))
	handle("POST /api/v1/icon-library", RequirePermission(rbac.PermIconsManage)(http.HandlerFunc(s.handleCreateIconLibraryFile)))
	handle("GET /api/v1/icon-library/{id}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetIconLibraryFile)))
	handle("PUT /api/v1/icon-library/{id}", RequirePermission(rbac.PermIconsManage)(http.HandlerFunc(s.handleSaveIconLibraryFile)))
	handle("POST /api/v1/icon-library/{id}/rename", RequirePermission(rbac.PermIconsManage)(http.HandlerFunc(s.handleRenameIconLibraryFile)))
	handle("DELETE /api/v1/icon-library/{id}", RequirePermission(rbac.PermIconsManage)(http.HandlerFunc(s.handleDeleteIconLibraryFile)))
	handle("DELETE /api/v1/icon-library/{id}/draft", RequirePermission(rbac.PermIconsManage)(http.HandlerFunc(s.handleDiscardIconLibraryDraft)))
	handle("GET /api/v1/icon-library/{id}/revisions", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleIconLibraryRevisions)))
	handle("PUT /api/v1/categories/{id}/running-low", RequirePermission(rbac.PermStockRecord)(http.HandlerFunc(s.handleSetRunningLow)))
	handle("GET /api/v1/categories/{id}/fields", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetCategoryEffectiveFields)))
	handle("POST /api/v1/categories/effective-fields", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleEffectiveFieldsForAsset)))
	handle("POST /api/v1/categories/{id}/fields", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleAssignCategoryField)))
	handle("DELETE /api/v1/categories/{id}/fields/{field_id}", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleRemoveCategoryField)))
	handle("GET /api/v1/categories/{id}/relation-types", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleCategoryRelationTypes)))
	handle("PUT /api/v1/categories/{id}/relation-types", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSetCategoryRelationTypes)))
	handle("PUT /api/v1/categories/{id}/scan-template", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSetCategoryScanTemplate)))
	handle("GET /api/v1/scan/{code}", OpenToPublic(RequirePermission(rbac.PermAssetsScan)(http.HandlerFunc(s.handleScan))))
	handle("GET /api/v1/codes/{code}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleAssetsByCode)))
	handle("GET /api/v1/categories/scan-conflicts", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleScanConflicts)))
	handle("PUT /api/v1/categories/{id}/label-template", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSetCategoryLabelTemplate)))
	handle("GET /api/v1/categories/label-conflicts", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleLabelConflicts)))

	// Hooks on assets (docs/hooks.md)
	handle("GET /api/v1/hooks", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListHooks)))
	handle("POST /api/v1/hooks", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSaveHook)))
	handle("PUT /api/v1/hooks/{id}", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSaveHook)))
	handle("DELETE /api/v1/hooks/{id}", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleDeleteHook)))
	handle("GET /api/v1/categories/{id}/hooks", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleCategoryHooks)))
	handle("PUT /api/v1/categories/{id}/hooks", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleSetCategoryHooks)))
	handle("POST /api/v1/assets/{id}/hooks/{key}", RequirePermission(rbac.PermAssetsHook)(http.HandlerFunc(s.handleTriggerHook)))
	handle("GET /api/v1/assets/{id}/hooks/replies", RequirePermission(rbac.PermAssetsHook)(http.HandlerFunc(s.handleHookReplies)))
	handle("GET /api/v1/events/live", RequirePermission(rbac.PermEventsRead)(http.HandlerFunc(s.handleLiveEvents)))
	// The same events, for those who poll, and answers to hooks from them.
	handle("GET /api/v1/events", RequirePermission(rbac.PermEventsRead)(http.HandlerFunc(s.handleListEvents)))
	handle("POST /api/v1/events/{id}/reply", RequirePermission(rbac.PermEventsRead)(http.HandlerFunc(s.handleReplyToEvent)))
	// Relays (docs/relays.md) connect with their own credential, not a
	// session or an API token.
	handleFunc("GET /api/v1/relay/live", s.handleRelayLive)
	// Pairing relays (docs/relays.md#pairing): a relay joins with its
	// code, and renews with its credential.
	handleFunc("POST /api/v1/relays/join", s.handleJoinRelay)
	handleFunc("POST /api/v1/relays/renew", s.handleRenewRelay)
	handle("GET /api/v1/relays", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleListRelays)))
	handle("POST /api/v1/relays", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleCreateRelay)))
	handle("POST /api/v1/relays/{id}/code", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleRelayCode)))
	handle("DELETE /api/v1/relays/{id}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleRevokeRelay)))
	handle("POST /api/v1/relays/mesh/rotate", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleRotateRelayMesh)))
	// Machines (docs/machines.md, #411): a machine pairs once, with its
	// code, and is then given jobs. Joining takes no session: the code is
	// what authenticates it.
	handleFunc("POST /api/v1/machines/join", s.handleJoinMachine)
	handle("GET /api/v1/machines", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleListMachines)))
	handle("POST /api/v1/machines", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleCreateMachine)))
	handle("POST /api/v1/machines/{id}/code", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleMachineCode)))
	handle("PUT /api/v1/machines/{id}/jobs", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetMachineJobs)))
	handle("DELETE /api/v1/machines/{id}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleRevokeMachine)))

	// Flows (docs/flows.md): flows.manage makes them; flows.run runs them, in
	// the scopes of their categories, which each handler checks.
	seeFlows := RequireAnyPermission(rbac.PermFlowsManage, rbac.PermFlowsRun)
	manageFlows := RequirePermission(rbac.PermFlowsManage)
	runFlows := RequirePermission(rbac.PermFlowsRun)
	handle("GET /api/v1/flows", seeFlows(http.HandlerFunc(s.handleListFlows)))
	handle("POST /api/v1/flows", manageFlows(http.HandlerFunc(s.handleSaveFlow)))
	handle("GET /api/v1/flow-starters", manageFlows(http.HandlerFunc(s.handleFlowStarters)))
	handle("GET /api/v1/flows/{slug}", seeFlows(http.HandlerFunc(s.handleGetFlow)))
	handle("PUT /api/v1/flows/{slug}", manageFlows(http.HandlerFunc(s.handleSaveFlow)))
	handle("DELETE /api/v1/flows/{slug}", manageFlows(http.HandlerFunc(s.handleDeleteFlow)))
	handle("GET /api/v1/flows/{slug}/qr.svg", seeFlows(http.HandlerFunc(s.handleFlowQR)))
	// A Search flow's page (#397): a public one for anyone, signed in or
	// not, as the public role signed out; any other for its runners.
	handle("GET /api/v1/flows/{slug}/search", OpenToPublic(http.HandlerFunc(s.handleFlowSearch)))
	handle("GET /api/v1/assets/{id}/flows", runFlows(http.HandlerFunc(s.handleAssetFlows)))
	handle("POST /api/v1/flows/{slug}/runs", runFlows(http.HandlerFunc(s.handleStartFlowRun)))
	handle("GET /api/v1/flows/{slug}/runs/{id}", runFlows(http.HandlerFunc(s.handleGetFlowRun)))
	handle("POST /api/v1/flows/{slug}/runs/{id}", runFlows(http.HandlerFunc(s.handleAnswerFlowRun)))
	handle("DELETE /api/v1/flows/{slug}/runs/{id}", runFlows(http.HandlerFunc(s.handleEndFlowRun)))

	// Reports: anyone who reads assets runs them; reports.manage edits them.
	handle("GET /api/v1/reports", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListReports)))
	handle("POST /api/v1/reports", RequirePermission(rbac.PermReportsManage)(http.HandlerFunc(s.handleSaveReport)))
	handle("POST /api/v1/reports/preview", RequirePermission(rbac.PermReportsManage)(http.HandlerFunc(s.handlePreviewReport)))
	handle("GET /api/v1/reports/{id}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetReport)))
	handle("PUT /api/v1/reports/{id}", RequirePermission(rbac.PermReportsManage)(http.HandlerFunc(s.handleSaveReport)))
	handle("DELETE /api/v1/reports/{id}", RequirePermission(rbac.PermReportsManage)(http.HandlerFunc(s.handleDeleteReport)))
	handle("POST /api/v1/reports/{id}/default", RequirePermission(rbac.PermReportsManage)(http.HandlerFunc(s.handleSetDefaultScanTemplate)))
	handle("GET /api/v1/reports/{id}/run", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleRunReport)))
	handle("GET /api/v1/reports/{id}/sections/{n}/csv", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleReportCSV)))
	handle("GET /api/v1/reports/{id}/export.pdf", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleReportPDF)))
	handle("GET /api/v1/reports/{id}/sections/{n}/xlsx", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleReportSectionXLSX)))
	handle("GET /api/v1/reports/{id}/xlsx", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleReportXLSX)))

	// Relation types, for links between assets
	handle("GET /api/v1/relation-types", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListRelationTypes)))
	handle("POST /api/v1/relation-types", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleCreateRelationType)))
	handle("PUT /api/v1/relation-types/{id}", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleUpdateRelationType)))
	handle("DELETE /api/v1/relation-types/{id}", RequirePermission(rbac.PermCategoriesManage)(http.HandlerFunc(s.handleDeleteRelationType)))

	// Asset Registry & Dynamic Field Values endpoints
	handle("GET /api/v1/assets", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListAssets)))
	handle("GET /api/v1/assets/export.csv", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleExportAssets)))
	handle("GET /api/v1/assets/export.pdf", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleExportAssetsPDF)))
	handle("GET /api/v1/assets/sheets.pdf", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleAssetSheets)))
	handle("GET /api/v1/assets/stocktake.pdf", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleStocktake)))
	handle("GET /api/v1/assets/{id}/sheet.pdf", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleAssetSheet)))
	// Graphs of followed links (docs/data-model.md#following-links).
	handle("GET /api/v1/assets/graph", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleMapGraph)))
	handle("GET /api/v1/assets/graph.svg", RequirePermission(rbac.PermAssetsRead)(s.handleMapGraphDrawing("svg")))
	handle("GET /api/v1/assets/graph.pdf", RequirePermission(rbac.PermAssetsRead)(s.handleMapGraphDrawing("pdf")))
	handle("GET /api/v1/assets/{id}/graph", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleAssetGraph)))
	handle("GET /api/v1/assets/{id}/graph.svg", RequirePermission(rbac.PermAssetsRead)(s.handleAssetGraphDrawing("svg")))
	handle("GET /api/v1/assets/{id}/graph.pdf", RequirePermission(rbac.PermAssetsRead)(s.handleAssetGraphDrawing("pdf")))
	// Documents' settings (docs/reports.md#pdf): read by those who make
	// them, for their defaults.
	handle("GET /api/v1/settings/documents", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleDocumentSettings)))
	handle("PUT /api/v1/settings/documents", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetDocumentSettings)))
	handle("GET /api/v1/settings/purchase-orders", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleOrderNumbering)))
	handle("PUT /api/v1/settings/purchase-orders", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetOrderNumbering)))
	handle("GET /api/v1/settings/loan-reminders", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleLoanReminderSettings)))
	handle("PUT /api/v1/settings/loan-reminders", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetLoanReminderSettings)))
	handle("GET /api/v1/settings/review", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleReviewSettings)))
	handle("PUT /api/v1/settings/review", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetReviewSettings)))
	handle("GET /api/v1/settings/rfid", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleRFIDSettings)))
	handle("PUT /api/v1/settings/rfid", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetRFIDSettings)))
	handle("GET /api/v1/settings/lasers", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleLaserCameraSettings)))
	handle("PUT /api/v1/settings/lasers", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetLaserCameraSettings)))
	// The installed app (docs/installing.md#on-a-phone): its settings, read by
	// anyone, as its manifest is.
	handleFunc("GET /api/v1/settings/app", s.handleAppSettings)
	handle("PUT /api/v1/settings/app", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetAppSettings)))
	handle("POST /api/v1/settings/app/icon", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleUploadAppIcon)))
	// Using it offline (docs/installing.md#offline): the copy a person's app
	// keeps, the shopping list, and how the copies are kept.
	handle("GET /api/v1/offline", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleOfflineCopy)))
	handle("GET /api/v1/shopping", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleShoppingList)))
	handle("GET /api/v1/settings/offline", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleOfflineSettings)))
	handle("PUT /api/v1/settings/offline", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetOfflineSettings)))
	// Searching (docs/data-model.md#search): whether a search's one result
	// opens straight away, read by those who search.
	handle("GET /api/v1/settings/time", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleTimeSettings)))
	handle("PUT /api/v1/settings/time", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetTimeSettings)))
	handle("GET /api/v1/settings/search", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleSearchSettings)))
	handle("PUT /api/v1/settings/search", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetSearchSettings)))
	// Saved searches (docs/data-model.md#saved-searches): each its
	// person's own, and those shared listed for all who read assets.
	readsAssets := RequirePermission(rbac.PermAssetsRead)
	handle("GET /api/v1/searches", readsAssets(http.HandlerFunc(s.handleListSavedSearches)))
	handle("POST /api/v1/searches", RequirePerson(readsAssets(http.HandlerFunc(s.handleCreateSavedSearch))))
	handle("PUT /api/v1/searches/{id}", RequirePerson(readsAssets(http.HandlerFunc(s.handleUpdateSavedSearch))))
	handle("DELETE /api/v1/searches/{id}", RequirePerson(readsAssets(http.HandlerFunc(s.handleDeleteSavedSearch))))
	handle("GET /api/v1/searches/{id}/assets", readsAssets(http.HandlerFunc(s.handleRunSavedSearch)))
	// The assistant beside the page (docs/assistant.md): settings.manage
	// sets it up and writes its guides; assistant.use talks with it, as a
	// person signed in. Conversations are each person's own.
	handle("GET /api/v1/settings/assistant", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleAssistantSettings)))
	handle("PUT /api/v1/settings/assistant", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetAssistantSettings)))
	handle("GET /api/v1/assistant", RequirePerson(http.HandlerFunc(s.handleAssistantStatus)))
	seeGuides := RequireAnyPermission(rbac.PermAssistantUse, rbac.PermSettingsManage)
	manageGuides := RequirePermission(rbac.PermSettingsManage)
	handle("GET /api/v1/assistant/guides", seeGuides(http.HandlerFunc(s.handleListGuides)))
	handle("POST /api/v1/assistant/guides", manageGuides(http.HandlerFunc(s.handleSaveGuide)))
	handle("GET /api/v1/assistant/guides/{slug}", seeGuides(http.HandlerFunc(s.handleGetGuide)))
	handle("PUT /api/v1/assistant/guides/{slug}", manageGuides(http.HandlerFunc(s.handleSaveGuide)))
	handle("DELETE /api/v1/assistant/guides/{slug}", manageGuides(http.HandlerFunc(s.handleDeleteGuide)))
	handle("GET /api/v1/assistant/guides/{slug}/qr.svg", seeGuides(http.HandlerFunc(s.handleGuideQR)))
	useAssistant := func(h http.HandlerFunc) http.Handler {
		return RequirePerson(RequirePermission(rbac.PermAssistantUse)(h))
	}
	handle("GET /api/v1/assistant/conversations", RequirePerson(http.HandlerFunc(s.handleListConversations)))
	handle("POST /api/v1/assistant/conversations", useAssistant(s.handleStartConversation))
	handle("GET /api/v1/assistant/conversations/{id}", RequirePerson(http.HandlerFunc(s.handleGetConversation)))
	handle("DELETE /api/v1/assistant/conversations/{id}", RequirePerson(http.HandlerFunc(s.handleDeleteConversation)))
	handle("POST /api/v1/assistant/conversations/{id}/messages", useAssistant(s.handleSendMessage))
	handle("POST /api/v1/assistant/conversations/{id}/confirm", useAssistant(s.handleConfirmCall))
	handle("GET /api/v1/assets/export.xlsx", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleExportAssetsXLSX)))
	handle("POST /api/v1/assets/import/preview", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleImportPreview)))
	handle("POST /api/v1/assets/import", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleImport)))
	handle("POST /api/v1/assets", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleCreateAsset)))
	handle("GET /api/v1/assets/{id}/scene", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleAssetScene)))
	handle("GET /api/v1/assets/{id}/scene/image", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleSceneImage)))
	handle("PUT /api/v1/assets/{id}/placement", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handlePlaceAsset)))
	handle("DELETE /api/v1/assets/{id}/placement", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handlePlaceAsset)))
	handle("GET /api/v1/assets/{id}/copy", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleCopyAsset)))
	handle("GET /api/v1/assets/{id}", OpenToPublic(RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetAsset))))
	handle("PUT /api/v1/assets/{id}", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleUpdateAsset)))
	handle("DELETE /api/v1/assets/{id}", RequirePermission(rbac.PermAssetsDelete)(http.HandlerFunc(s.handleDeleteAsset)))
	handle("POST /api/v1/assets/{id}/restore", RequirePermission(rbac.PermAssetsDelete)(http.HandlerFunc(s.handleRestoreAsset)))
	handle("POST /api/v1/assets/{id}/quantity", RequirePermission(rbac.PermStockRecord)(http.HandlerFunc(s.handleAdjustQuantity)))
	handle("PUT /api/v1/assets/{id}/running-low", RequirePermission(rbac.PermStockRecord)(http.HandlerFunc(s.handleSetAssetRunningLow)))
	handle("POST /api/v1/assets/{id}/move", RequirePermission(rbac.PermStockRecord)(http.HandlerFunc(s.handleMoveStock)))
	handle("POST /api/v1/assets/{id}/review", RequireAnyPermission(rbac.PermAssetsConfirm, rbac.PermAssetsVerify)(http.HandlerFunc(s.handleReviewAsset)))
	handle("POST /api/v1/assets/{id}/proposal/accept", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleAcceptProposal)))
	handle("POST /api/v1/assets/{id}/proposal/reject", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleRejectProposal)))
	handle("GET /api/v1/review", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleReviewSummary)))
	handle("PUT /api/v1/assets/{id}/condition", RequireAnyPermission(rbac.PermAssetsReport, rbac.PermAssetsWrite)(http.HandlerFunc(s.handleSetAssetCondition)))
	// Attachments (docs/data-model.md#attachments); the photo routes are
	// kept as they were, for an asset's image attachments.
	handle("GET /api/v1/assets/{id}/attachments", OpenToPublic(RequirePermission(rbac.PermAssetsRead)(s.handleListAttachments(models.OwnerAsset))))
	handle("POST /api/v1/assets/{id}/attachments", RequirePermission(rbac.PermAssetsWrite)(s.handleAddAttachment(models.OwnerAsset)))
	handle("PUT /api/v1/assets/{id}/attachments", RequirePermission(rbac.PermAssetsWrite)(s.handleReorderAttachments(models.OwnerAsset)))
	handle("POST /api/v1/assets/{id}/attachments/copy", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleCopyAttachments)))
	handle("GET /api/v1/assets/{id}/attachments/{attachment_id}", OpenToPublic(RequirePermission(rbac.PermAssetsRead)(s.handleGetAttachment(models.OwnerAsset))))
	handle("PUT /api/v1/assets/{id}/attachments/{attachment_id}", RequirePermission(rbac.PermAssetsWrite)(s.handleUpdateAttachment(models.OwnerAsset)))
	handle("DELETE /api/v1/assets/{id}/attachments/{attachment_id}", RequirePermission(rbac.PermAssetsWrite)(s.handleRemoveAttachment(models.OwnerAsset)))
	handle("POST /api/v1/assets/{id}/photos", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleUploadPhoto)))
	handle("POST /api/v1/assets/{id}/photos/copy", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleCopyPhotos)))
	handle("PUT /api/v1/assets/{id}/photos", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleReorderPhotos)))
	handle("GET /api/v1/assets/{id}/photos/{photo_id}", OpenToPublic(RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetPhoto))))
	handle("DELETE /api/v1/assets/{id}/photos/{photo_id}", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleRemovePhoto)))
	handle("POST /api/v1/assets/{id}/links", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleAddLink)))
	handle("DELETE /api/v1/assets/{id}/links/{link_id}", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleRemoveLink)))
	lending := RequireAnyPermission(rbac.PermAssetsBorrow, rbac.PermAssetsLend)
	handle("POST /api/v1/assets/{id}/checkout", lending(http.HandlerFunc(s.handleCheckOut)))
	handle("POST /api/v1/assets/{id}/checkin", lending(http.HandlerFunc(s.handleCheckIn)))
	handle("GET /api/v1/loans", RequirePermission(rbac.PermAssetsTrack)(http.HandlerFunc(s.handleListLoans)))
	handle("GET /api/v1/people", RequireAnyPermission(rbac.PermAssetsLend, rbac.PermUsersManage)(http.HandlerFunc(s.handleListPeople)))
	handle("GET /api/v1/assets/{id}/history", OpenToPublic(RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleAssetHistory))))

	// Comments (docs/comments.md): on assets, categories, loans and flows'
	// filings, read as what they are on is, and written with
	// comments.write in its scopes.
	readComments := RequirePermission(rbac.PermAssetsRead)
	writeComments := RequirePermission(rbac.PermCommentsWrite)
	handle("GET /api/v1/assets/{id}/comments", OpenToPublic(readComments(s.handleListComments(models.CommentOnAsset))))
	handle("POST /api/v1/assets/{id}/comments", writeComments(s.handleAddComment(models.CommentOnAsset)))
	handle("POST /api/v1/assets/{id}/comments/attachments", writeComments(s.handleCommentAttachment(models.OwnerAsset)))
	handle("GET /api/v1/assets/{id}/comments/people", writeComments(s.handleCommentPeople(models.CommentOnAsset)))
	handle("GET /api/v1/categories/{id}/comments", readComments(s.handleListComments(models.CommentOnCategory)))
	handle("POST /api/v1/categories/{id}/comments", writeComments(s.handleAddComment(models.CommentOnCategory)))
	handle("POST /api/v1/categories/{id}/comments/attachments", writeComments(s.handleCommentAttachment(models.OwnerCategory)))
	handle("GET /api/v1/categories/{id}/comments/people", writeComments(s.handleCommentPeople(models.CommentOnCategory)))
	handle("GET /api/v1/loans/{id}/comments", readComments(s.handleListComments(models.CommentOnLoan)))
	handle("POST /api/v1/loans/{id}/comments", writeComments(s.handleAddComment(models.CommentOnLoan)))
	handle("GET /api/v1/loans/{id}/comments/people", writeComments(s.handleCommentPeople(models.CommentOnLoan)))
	handle("GET /api/v1/assets/{id}/filings", readComments(http.HandlerFunc(s.handleListFilings)))
	handle("GET /api/v1/assets/{id}/filings/{flow_id}/comments", readComments(s.handleListComments(models.CommentOnFiling)))
	handle("POST /api/v1/assets/{id}/filings/{flow_id}/comments", writeComments(s.handleAddComment(models.CommentOnFiling)))
	handle("GET /api/v1/assets/{id}/filings/{flow_id}/comments/people", writeComments(s.handleCommentPeople(models.CommentOnFiling)))
	handle("GET /api/v1/comments", readComments(http.HandlerFunc(s.handleSearchComments)))
	handle("GET /api/v1/comments/{id}", readComments(http.HandlerFunc(s.handleGetComment)))
	handle("PUT /api/v1/comments/{id}", writeComments(http.HandlerFunc(s.handleEditComment)))
	handle("DELETE /api/v1/comments/{id}", RequireAnyPermission(rbac.PermCommentsWrite, rbac.PermCommentsModerate)(http.HandlerFunc(s.handleDeleteComment)))
	handle("GET /api/v1/comments/{id}/history", readComments(http.HandlerFunc(s.handleCommentHistory)))
	handle("POST /api/v1/markdown", RequireAuth(http.HandlerFunc(s.handleRenderMarkdown)))

	// Label templates
	handle("GET /api/v1/templates", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListTemplates)))
	handle("POST /api/v1/templates", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handleCreateTemplate)))
	handle("GET /api/v1/templates/{id}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetTemplate)))
	handle("PUT /api/v1/templates/{id}", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handleUpdateTemplate)))
	handle("DELETE /api/v1/templates/{id}", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handleDeleteTemplate)))
	handle("POST /api/v1/templates/{id}/clone", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handleCloneTemplate)))

	// Images placed on labels
	handle("GET /api/v1/images", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListImages)))
	handle("POST /api/v1/images", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handleUploadImage)))
	handle("GET /api/v1/images/{id}", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetImage)))
	handle("GET /api/v1/images/{id}/content", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleGetImageContent)))
	handle("DELETE /api/v1/images/{id}", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handleDeleteImage)))

	// Label rendering and export
	handle("GET /api/v1/assets/{id}/label", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleAssetLabel)))
	handle("POST /api/v1/templates/preview", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handlePreviewTemplate)))
	handle("POST /api/v1/templates/preview-data", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handlePreviewData)))
	handle("POST /api/v1/templates/adapt", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handleAdaptTemplate)))
	handle("POST /api/v1/templates/range", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handleTemplateRange)))
	handle("POST /api/v1/templates/import-svg", RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handleImportSVG)))
	handle("POST /api/v1/labels/export", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleExportLabels)))
	handle("POST /api/v1/labels/options", RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleLabelOptions)))
	handle("GET /api/v1/generators", OpenToPublic(RequirePermission(rbac.PermAssetsRead)(http.HandlerFunc(s.handleListGenerators))))
	handle("GET /api/v1/generators/{type}/next-code", RequirePermission(rbac.PermAssetsWrite)(http.HandlerFunc(s.handleNextCode)))

	// Network printers
	// Template designers read printers too, for their media size and DPI.
	canSeePrinters := RequireAnyPermission(rbac.PermLabelsPrint, rbac.PermSettingsManage, rbac.PermTemplatesManage)
	handle("GET /api/v1/printers/drivers", canSeePrinters(http.HandlerFunc(s.handlePrinterDrivers)))
	handle("GET /api/v1/printers", canSeePrinters(http.HandlerFunc(s.handleListPrinters)))
	handle("GET /api/v1/printers/{id}", canSeePrinters(http.HandlerFunc(s.handleGetPrinter)))
	handle("POST /api/v1/printers/{id}/fit", canSeePrinters(http.HandlerFunc(s.handlePrinterFit)))
	handle("POST /api/v1/printers", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleCreatePrinter)))
	handle("PUT /api/v1/printers/{id}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleUpdatePrinter)))
	handle("POST /api/v1/printers/{id}/changes", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handlePrinterChanges)))
	handle("DELETE /api/v1/printers/{id}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleDeletePrinter)))
	handle("POST /api/v1/printers/{id}/print", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handlePrint)))
	handle("GET /api/v1/printers/{id}/print/browser", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleBrowserPrint)))
	handle("POST /api/v1/printers/{id}/test-print", RequirePermission(rbac.PermLabelsPrint)(RequirePermission(rbac.PermTemplatesManage)(http.HandlerFunc(s.handleTestPrint))))
	// Lasers, one-shot printers (docs/printing.md#lasers): labels.print
	// prepares a job; framing and starting it are for a person at the
	// machine holding lasers.run; anyone who may print stops it.
	handle("GET /api/v1/printers/{id}/materials", canSeePrinters(http.HandlerFunc(s.handleListMaterials)))
	handle("PUT /api/v1/printers/{id}/materials/{material}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSaveMaterial)))
	handle("DELETE /api/v1/printers/{id}/materials/{material}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleDeleteMaterial)))
	handle("GET /api/v1/printers/{id}/status", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleLaserStatus)))
	handle("GET /api/v1/printers/{id}/jobs", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleListLaserJobs)))
	handle("POST /api/v1/printers/{id}/jobs", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handlePrepareLaserJob)))
	handle("GET /api/v1/printers/{id}/jobs/{job}", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleGetLaserJob)))
	handle("GET /api/v1/printers/{id}/jobs/{job}/preview", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleLaserJobPreview)))
	handle("POST /api/v1/printers/{id}/jobs/{job}/frame", atTheMachine(http.HandlerFunc(s.handleFrameLaserJob)))
	handle("POST /api/v1/printers/{id}/jobs/{job}/start", atTheMachine(http.HandlerFunc(s.handleStartLaserJob)))
	handle("POST /api/v1/printers/{id}/jobs/{job}/pause", RequireAnyPermission(rbac.PermLabelsPrint, rbac.PermLasersRun)(http.HandlerFunc(s.handlePauseLaserJob)))
	handle("POST /api/v1/printers/{id}/jobs/{job}/cancel", RequireAnyPermission(rbac.PermLabelsPrint, rbac.PermLasersRun)(http.HandlerFunc(s.handleCancelLaserJob)))
	// A laser's camera (docs/printing.md#camera-alignment): calibrating it
	// and measuring a workpiece take photos and nothing else; the marks
	// are engraved by a job prepared here, framed and started as any is.
	handle("GET /api/v1/printers/{id}/calibration", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleGetLaserCalibration)))
	handle("POST /api/v1/printers/{id}/calibration", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleCalibrateLaserCamera)))
	handle("DELETE /api/v1/printers/{id}/calibration", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleDeleteLaserCalibration)))
	handle("POST /api/v1/printers/{id}/calibration/marks", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handlePrepareCalibrationMarks)))
	handle("POST /api/v1/printers/{id}/camera/measure", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleMeasureWorkpiece)))
	handle("GET /api/v1/printers/{id}/camera/view", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleLaserCameraView)))
	handle("GET /api/v1/label-stock", canSeePrinters(http.HandlerFunc(s.handleListLabelStock)))
	handle("POST /api/v1/label-stock", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleCreateLabelStock)))
	handle("PUT /api/v1/label-stock/{id}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleUpdateLabelStock)))
	handle("DELETE /api/v1/label-stock/{id}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleDeleteLabelStock)))
	handle("GET /api/v1/printer-pools", canSeePrinters(http.HandlerFunc(s.handleListPools)))
	handle("GET /api/v1/printer-pools/{id}", canSeePrinters(http.HandlerFunc(s.handleGetPool)))
	handle("POST /api/v1/printer-pools", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSavePool)))
	handle("PUT /api/v1/printer-pools/{id}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSavePool)))
	handle("DELETE /api/v1/printer-pools/{id}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleDeletePool)))
	// Displays (docs/printing.md#displays): what each shows, refreshing it,
	// and the tokens and image of those that pull. A display's image
	// checks its own token, or else that the caller may see printers.
	handle("GET /api/v1/displays", canSeePrinters(http.HandlerFunc(s.handleListDisplays)))
	handle("GET /api/v1/displays/{id}", canSeePrinters(http.HandlerFunc(s.handleGetDisplay)))
	handle("POST /api/v1/displays/{id}/refresh", RequirePermission(rbac.PermLabelsPrint)(http.HandlerFunc(s.handleRefreshDisplay)))
	handle("GET /api/v1/displays/{id}/tokens", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleListDisplayTokens)))
	handle("POST /api/v1/displays/{id}/tokens", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleCreateDisplayToken)))
	handle("DELETE /api/v1/displays/{id}/tokens/{token}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleRevokeDisplayToken)))
	handleFunc("GET /api/v1/displays/{id}/image", s.handleDisplayImage)
	handle("GET /api/v1/settings/displays", canSeePrinters(http.HandlerFunc(s.handleDisplaySettings)))
	handle("PUT /api/v1/settings/displays", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleSetDisplaySettings)))
	// TRMNL's "bring your own server" API, for TRMNL displays, each by its
	// own token (docs/printing.md#trmnl).
	handleFunc("GET "+trmnlSetupPath, s.handleTRMNLSetup)
	handleFunc("GET "+trmnlDisplayPath, s.handleTRMNLDisplay)
	handleFunc("POST "+trmnlLogPath, s.handleTRMNLLog)

	// The spool, a print queue for labels (docs/printing.md)
	printing := func(h http.HandlerFunc) http.Handler { return RequirePermission(rbac.PermLabelsPrint)(h) }
	handle("GET /api/v1/spool", printing(s.handleListSpool))
	handle("POST /api/v1/spool", printing(s.handleAddToSpool))
	handle("PATCH /api/v1/spool", printing(s.handleUpdateSpool))
	handle("POST /api/v1/spool/remove", printing(s.handleRemoveFromSpool))
	handle("POST /api/v1/spool/requeue", printing(s.handleRequeueSpool))
	handle("POST /api/v1/spool/download", printing(s.handleDownloadSpool))
	handle("POST /api/v1/spool/print", printing(s.handlePrintSpool))
	handle("GET /api/v1/spool/jobs", printing(s.handleListSpoolJobs))
	handle("POST /api/v1/spool/jobs/{id}/cancel", printing(s.handleCancelSpoolJob))
	handle("POST /api/v1/spool/jobs/{id}/resend", printing(s.handleResendSpoolJob))

	// Incoming hooks (docs/hooks.md#incoming-hooks): settings.manage makes
	// them, from a signed-in session, since each is a standing credential a
	// token must not mint; their addresses take requests from outside,
	// authenticated by each hook's own secret.
	saveIncoming := func(h http.HandlerFunc) http.Handler {
		return RequireAuth(RequirePermission(rbac.PermSettingsManage)(h))
	}
	handle("GET /api/v1/incoming", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleListIncoming)))
	handle("POST /api/v1/incoming", saveIncoming(s.handleSaveIncoming))
	handle("GET /api/v1/incoming/{id}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleGetIncoming)))
	handle("PUT /api/v1/incoming/{id}", saveIncoming(s.handleSaveIncoming))
	handle("DELETE /api/v1/incoming/{id}", RequirePermission(rbac.PermSettingsManage)(http.HandlerFunc(s.handleDeleteIncoming)))
	handleFunc("POST /api/v1/incoming/{id}", s.handleIncoming)

	// Notification channels (docs/notifications.md)
	manage := func(h http.HandlerFunc) http.Handler { return RequirePermission(rbac.PermSettingsManage)(h) }
	handle("GET /api/v1/notifiers/drivers", manage(s.handleNotifierDrivers))
	handle("GET /api/v1/notifiers/deliveries", manage(s.handleListDeliveries))
	handle("POST /api/v1/notifiers/deliveries/{id}/retry", manage(s.handleRetryDelivery))
	handle("GET /api/v1/notifiers", manage(s.handleListChannels))
	handle("POST /api/v1/notifiers", manage(s.handleCreateChannel))
	handle("GET /api/v1/notifiers/{id}", manage(s.handleGetChannel))
	handle("PUT /api/v1/notifiers/{id}", manage(s.handleUpdateChannel))
	handle("DELETE /api/v1/notifiers/{id}", manage(s.handleDeleteChannel))
	handle("POST /api/v1/notifiers/{id}/test", manage(s.handleTestChannel))

	// The web interface: every other GET, including client-side routes
	// Signing assistants in by OAuth (docs/mcp.md).
	s.oauthRoutes(mux, handle)

	// MCP (docs/mcp.md): the API again, as tools for assistants.
	mcp := s.mcpHandler()
	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		mux.Handle(method+" /api/v1/mcp", mcp)
	}

	// The web app manifest and its icons, for installing BAM! on a phone:
	// files of the web interface, not API routes, though drawn from the
	// settings.
	mux.HandleFunc("GET /manifest.webmanifest", s.handleManifest)
	mux.HandleFunc("GET /app-icons/{file}", s.handleAppIcon)
	mux.Handle("GET /", webui.Handler())

	// Wrap root handler with session extraction middleware
	// The configuration was validated when loaded, so the proxies parse.
	proxies, _ := config.ParseProxies(cfg.Server.TrustedProxies)
	rootHandler := ClientAddresses(proxies)(LimitRequestBodies(RefuseUnstorableText(Authenticate(st)(s.PokeLive(unknownAPIRoutes(mux))))))
	if testOIDC != nil {
		// The test provider stands beside BAM!, not behind its sign-in: the
		// bearer tokens its userinfo reads are its own, not BAM!'s.
		app := rootHandler
		rootHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/test-oidc/") {
				testOIDC.ServeHTTP(w, r)
				return
			}
			app.ServeHTTP(w, r)
		})
	}

	s.httpServer = &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
		Handler:      rootHandler,
		ReadTimeout:  requestTimeout,
		WriteTimeout: requestTimeout,
		IdleTimeout:  60 * time.Second,
	}

	return s
}

// unknownAPIRoutes answers 404 for a path under /api/ that no route has,
// by any method, as an unknown GET is answered: the mux would say 405, as
// the web interface takes every other GET. A route that has the path by
// another method is still 405. So a route that is gone, such as those of
// actions before they were hooks (#173), is not found whatever the method.
func unknownAPIRoutes(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/") {
			if _, pattern := mux.Handler(r); pattern == "" && !routed(mux, r) {
				writeJSONError(w, http.StatusNotFound, "Not found")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

// routed reports whether any route but the web interface's has r's path,
// by any method.
func routed(mux *http.ServeMux, r *http.Request) bool {
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		probe := r.Clone(r.Context())
		probe.Method = method
		if _, pattern := mux.Handler(probe); pattern != "" && pattern != "GET /" {
			return true
		}
	}
	return false
}

// CheckStorage says which store holds uploaded files, and checks that it
// can be reached and written.
func (s *Server) CheckStorage(ctx context.Context) (string, error) {
	return fmt.Sprint(s.blobs), filestore.Check(ctx, s.blobs)
}

// Handler returns the underlying http.Handler (useful for httptest).
func (s *Server) Handler() http.Handler {
	return s.httpServer.Handler
}

// Start begins listening and serving HTTP requests.
func (s *Server) Start() error {
	return s.httpServer.ListenAndServe()
}

// Shutdown gracefully shuts down the server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	status := "healthy"
	dbStatus := "connected"
	httpCode := http.StatusOK

	if err := s.store.Ping(); err != nil {
		status = "degraded"
		dbStatus = fmt.Sprintf("disconnected: %v", err)
		httpCode = http.StatusServiceUnavailable
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpCode)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":   status,
		"database": dbStatus,
		"time":     time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ready": true,
	})
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	commit, modified := buildCommit()
	_ = json.NewEncoder(w).Encode(map[string]any{
		"name":     "BAM! (Boring Asset Manager)",
		"version":  Version,
		"commit":   commit,
		"modified": modified,
		"base_url": s.cfg.Server.BaseURL,
		"dialect":  s.store.Dialect,
		"mcp":      s.cfg.MCP.Enabled,
	})
}

// actingStore is the store with changes attributed to the signed-in user, or
// the API token, for the events they cause, and to the assistant they were
// made through, if an MCP tool made them.
func (s *Server) actingStore(r *http.Request) *store.Store {
	acting := s.actor(r)
	if via := mcpserver.ViaFrom(r.Context()); via != "" {
		acting = acting.Via(via)
	}
	return acting
}

func (s *Server) actor(r *http.Request) *store.Store {
	// An incoming hook acts as itself (docs/hooks.md#incoming-hooks).
	if in := currentIncoming(r.Context()); in != nil {
		return s.store.AsIncoming(in.hook.ID).Logging(in.log)
	}
	// A personal token acts as its user, so the user comes first.
	if u := CurrentUser(r.Context()); u != nil {
		return s.store.As(u.ID)
	}
	if t := CurrentToken(r.Context()); t != nil {
		return s.store.AsToken(t.ID)
	}
	return s.store
}

// buildCommit is the commit this binary was built from, shortened, and
// whether the working tree had changes, as Go records when building in a
// git checkout; empty when it was not.
func buildCommit() (commit string, modified bool) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", false
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			commit = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if len(commit) > 12 {
		commit = commit[:12]
	}
	return commit, modified
}
