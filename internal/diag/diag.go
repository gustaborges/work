// Package diag defines the typed failure categories the CLI reports. Each
// category has a fixed process exit code and a stable machine-readable token so
// that scripts can branch on outcomes; the human message is carried per-error
// and never interpolates repository contents, remote URLs, or environment
// secrets.
package diag

import (
	"errors"
	"fmt"
)

// Category classifies a failure. The zero Category is not valid; use one of the
// package-level values.
type Category struct {
	// Token is the stable, lowercase, hyphenated identifier emitted on stderr
	// and used by callers to recognise the outcome.
	Token string
	// Code is the process exit code for this category.
	Code int
}

// Categories, ordered by exit code. OK is the success sentinel and is never
// carried by an Error.
var (
	OK                     = Category{Token: "ok", Code: 0}
	Usage                  = Category{Token: "usage", Code: 2}
	InvalidPath            = Category{Token: "invalid-path", Code: 10}
	UnusableRepo           = Category{Token: "unusable-repo", Code: 11}
	NoBaseBranch           = Category{Token: "no-base-branch", Code: 12}
	InvalidBranchName      = Category{Token: "invalid-branch-name", Code: 13}
	BranchCollision        = Category{Token: "branch-collision", Code: 14}
	DestinationUnavailable = Category{Token: "destination-unavailable", Code: 15}
	BootstrapFailed        = Category{Token: "bootstrap-failed", Code: 16}
	MaterializationFailed  = Category{Token: "materialization-failed", Code: 17}
	Cancelled              = Category{Token: "cancelled", Code: 20}

	// F2 (daily cycle) categories.
	TargetNotFound     = Category{Token: "target-not-found", Code: 21}
	TargetArchived     = Category{Token: "target-archived", Code: 22}
	DirtyWorktree      = Category{Token: "dirty-worktree", Code: 23}
	ArchiveFailed      = Category{Token: "archive-failed", Code: 24}
	SnapshotUnreadable = Category{Token: "snapshot-unreadable", Code: 25}

	// F3 (local clone locator) categories. See internal/locator for the
	// resolution outcomes that produce 26-29; repository-ambiguous (30) is
	// constructed by the CLI when a resolved ambiguity cannot be prompted.
	NoRepositoryFound          = Category{Token: "no-repository-found", Code: 26}
	NoEligibleLocator          = Category{Token: "no-eligible-locator", Code: 27}
	RepositoryCandidateInvalid = Category{Token: "repository-candidate-invalid", Code: 28}
	LocatorFailed              = Category{Token: "locator-failed", Code: 29}
	RepositoryAmbiguous        = Category{Token: "repository-ambiguous", Code: 30}

	// F4 (plugin origins) categories.
	PluginInvalid          = Category{Token: "plugin-invalid", Code: 31}
	PluginAliasConflict    = Category{Token: "plugin-alias-conflict", Code: 32}
	PluginFallbackConflict = Category{Token: "plugin-fallback-conflict", Code: 33}
	PluginInstallFailed    = Category{Token: "plugin-install-failed", Code: 34}
	StarterNotMatched      = Category{Token: "starter-not-matched", Code: 35}
	StarterAmbiguous       = Category{Token: "starter-ambiguous", Code: 36}
	StarterResponseInvalid = Category{Token: "starter-response-invalid", Code: 37}
	ConventionUnknown      = Category{Token: "convention-unknown", Code: 38}
	// Manual link/import operation failures; automatic extension failures remain
	// warnings.
	ManualComponentUnavailable     = Category{Token: "manual-component-unavailable", Code: 39}
	ManualComponentAmbiguous       = Category{Token: "manual-component-ambiguous", Code: 40}
	NoEligibleComponent            = Category{Token: "no-eligible-component", Code: 41}
	RequiredInputMissing           = Category{Token: "required-input-missing", Code: 42}
	LinkFailed                     = Category{Token: "link-failed", Code: 43}
	ExtensionStartFailed           = Category{Token: "extension-start-failed", Code: 44}
	ExtensionFailed                = Category{Token: "extension-failed", Code: 45}
	ExtensionResponseInvalid       = Category{Token: "extension-response-invalid", Code: 46}
	ExtensionOutputRefused         = Category{Token: "extension-output-refused", Code: 47}
	ExtensionPersistFailed         = Category{Token: "extension-persist-failed", Code: 48}
	ExtensionCleanupFailed         = Category{Token: "extension-cleanup-failed", Code: 49}
	PluginUpdateFailed             = Category{Token: "plugin-update-failed", Code: 50}
	PluginUninstallFailed          = Category{Token: "plugin-uninstall-failed", Code: 51}
	PluginPolicyDependency         = Category{Token: "plugin-policy-dependency", Code: 52}
	AdministrationConflict         = Category{Token: "administration-conflict", Code: 53}
	AdministrationRecoveryRequired = Category{Token: "administration-recovery-required", Code: 54}
	AdministrationCleanupFailed    = Category{Token: "administration-cleanup-failed", Code: 55}
	AdministrationBusy             = Category{Token: "administration-busy", Code: 56}

	// Marketplace distribution categories.
	MarketplaceInvalid           = Category{Token: "marketplace-invalid", Code: 57}
	MarketplaceNameConflict      = Category{Token: "marketplace-name-conflict", Code: 58}
	MarketplaceSourceUnavailable = Category{Token: "marketplace-source-unavailable", Code: 59}
	MarketplaceEntryUnavailable  = Category{Token: "marketplace-entry-unavailable", Code: 60}
	MarketplaceUpgradeFailed     = Category{Token: "marketplace-upgrade-failed", Code: 61}
	SkillTargetConflict          = Category{Token: "skill-target-conflict", Code: 62}
	SkillInstallBusy             = Category{Token: "skill-install-busy", Code: 63}
	SkillRecoveryRequired        = Category{Token: "skill-recovery-required", Code: 64}
	SkillCleanupPending          = Category{Token: "skill-cleanup-pending", Code: 65}
	SkillIOFailed                = Category{Token: "skill-io-failed", Code: 66}

	// RefreshFailed reports that some link check of `work refresh` failed; the
	// successful ones are saved.
	RefreshFailed = Category{Token: "refresh-failed", Code: 67}

	// Repository backlog categories.
	BacklogProviderFailed = Category{Token: "backlog-provider-failed", Code: 68}
	BacklogUnavailable    = Category{Token: "backlog-unavailable", Code: 69}
	BacklogConfigInvalid  = Category{Token: "backlog-config-invalid", Code: 70}
	BacklogCursorInvalid  = Category{Token: "backlog-cursor-invalid", Code: 71}

	// Review categories.
	ReviewUnsupported    = Category{Token: "review-unsupported", Code: 72}
	ReviewFetchFailed    = Category{Token: "review-fetch-failed", Code: 73}
	ReviewerAmbiguous    = Category{Token: "reviewer-ambiguous", Code: 74}
	ReviewContextMissing = Category{Token: "review-context-missing", Code: 75}
	ReviewBusy           = Category{Token: "review-busy", Code: 76}
	ReviewerFailed       = Category{Token: "reviewer-failed", Code: 77}
)

// All lists every category including OK, ordered by exit code. Tests assert the
// full table against this slice.
var All = []Category{
	OK, Usage, InvalidPath, UnusableRepo, NoBaseBranch, InvalidBranchName,
	BranchCollision, DestinationUnavailable, BootstrapFailed, MaterializationFailed,
	Cancelled, TargetNotFound, TargetArchived, DirtyWorktree, ArchiveFailed,
	SnapshotUnreadable, NoRepositoryFound, NoEligibleLocator, RepositoryCandidateInvalid,
	LocatorFailed, RepositoryAmbiguous,
	PluginInvalid, PluginAliasConflict, PluginFallbackConflict, PluginInstallFailed,
	StarterNotMatched, StarterAmbiguous, StarterResponseInvalid, ConventionUnknown,
	ManualComponentUnavailable, ManualComponentAmbiguous, NoEligibleComponent, RequiredInputMissing, LinkFailed, ExtensionStartFailed, ExtensionFailed, ExtensionResponseInvalid, ExtensionOutputRefused, ExtensionPersistFailed, ExtensionCleanupFailed,
	PluginUpdateFailed, PluginUninstallFailed, PluginPolicyDependency, AdministrationConflict, AdministrationRecoveryRequired, AdministrationCleanupFailed, AdministrationBusy,
	MarketplaceInvalid, MarketplaceNameConflict, MarketplaceSourceUnavailable, MarketplaceEntryUnavailable, MarketplaceUpgradeFailed,
	SkillTargetConflict, SkillInstallBusy, SkillRecoveryRequired, SkillCleanupPending, SkillIOFailed,
	RefreshFailed,
	BacklogProviderFailed, BacklogUnavailable, BacklogConfigInvalid, BacklogCursorInvalid,
	ReviewUnsupported, ReviewFetchFailed, ReviewerAmbiguous, ReviewContextMissing, ReviewBusy, ReviewerFailed,
}

// IsManualOperation reports whether c is one of the categories a manual link or
// import can fail with. Their errors retain an internal cause or provider
// stderr that the final renderer exposes only under WORK_DEBUG.
func (c Category) IsManualOperation() bool {
	switch c {
	case ManualComponentUnavailable, ManualComponentAmbiguous, NoEligibleComponent,
		RequiredInputMissing, LinkFailed, ExtensionStartFailed, ExtensionFailed,
		ExtensionResponseInvalid, ExtensionOutputRefused, ExtensionPersistFailed,
		ExtensionCleanupFailed:
		return true
	}
	return false
}

// Error is a failure tagged with a Category. Msg is shown to the user; Err, when
// present, is an internal cause kept for wrapping and never displayed.
//
// Summary and Hint are optional and drive only the interactive diagnostic
// renderer (contracts/diagnostics.md): Summary is a user-vocabulary statement of
// what failed, Hint the known next action. They never affect the non-interactive
// "error: <token>: <Msg>" line, the exit code, or the token.
type Error struct {
	Category Category
	Msg      string
	Err      error
	Summary  string
	Hint     string
}

func (e *Error) Error() string {
	if e.Err != nil && e.Msg == "" {
		return e.Err.Error()
	}
	return e.Msg
}

func (e *Error) Unwrap() error { return e.Err }

// Cause is an alias for Unwrap: the retained internal cause, or nil. It is
// surfaced to the user only through the WORK_DEBUG affordance, never in normal
// output (FR-016).
func (e *Error) Cause() error { return e.Err }

// WithSummary returns e with its interactive Summary set. It mutates and returns
// the receiver for fluent construction: diag.New(cat, msg).WithSummary(...).
func (e *Error) WithSummary(summary string) *Error {
	e.Summary = summary
	return e
}

// WithHint returns e with its interactive next-action Hint set.
func (e *Error) WithHint(hint string) *Error {
	e.Hint = hint
	return e
}

// New builds an Error with a literal message.
func New(c Category, msg string) *Error {
	return &Error{Category: c, Msg: msg}
}

// Newf builds an Error with a formatted message.
func Newf(c Category, format string, args ...any) *Error {
	return &Error{Category: c, Msg: fmt.Sprintf(format, args...)}
}

// Wrap builds an Error that carries an internal cause alongside the user message.
func Wrap(c Category, cause error, msg string) *Error {
	return &Error{Category: c, Msg: msg, Err: cause}
}

// Wrapf is Wrap with a formatted message.
func Wrapf(c Category, cause error, format string, args ...any) *Error {
	return &Error{Category: c, Msg: fmt.Sprintf(format, args...), Err: cause}
}

// ExitCode returns the process exit code for err: 0 when nil, the carried
// category's code for a *Error anywhere in the chain, otherwise 1.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	if d, ok := errors.AsType[*Error](err); ok {
		return d.Category.Code
	}
	return 1
}

// Token returns the stable token for err, or "error" when err carries no
// category.
func Token(err error) string {
	if d, ok := errors.AsType[*Error](err); ok {
		return d.Category.Token
	}
	return "error"
}

// Format renders the single stderr line "error: <token>: <message>".
func Format(err error) string {
	if err == nil {
		return ""
	}
	if d, ok := errors.AsType[*Error](err); ok {
		return fmt.Sprintf("error: %s: %s", d.Category.Token, d.Error())
	}
	return fmt.Sprintf("error: %s", err)
}

// Warning tokens: the stable outcomes of a failed extension. Unlike a
// Category they carry no exit code, because an extension failure never fails
// the command that ran it.
const (
	WarnExtensionStartFailed     = "extension-start-failed"
	WarnExtensionFailed          = "extension-failed"
	WarnExtensionResponseInvalid = "extension-response-invalid"
	WarnExtensionOutputRefused   = "extension-output-refused"
	WarnExtensionPersistFailed   = "extension-persist-failed"
	WarnExtensionInterrupted     = "extension-interrupted"
)

// Warning is a non-fatal outcome reported beside a successful command. Summary
// and Hint drive the interactive rendering; Cause is the retained internal
// detail, shown only under WORK_DEBUG. None of them may carry a link or
// metadata value or any content an extension produced.
type Warning struct {
	Token     string
	Summary   string
	Hint      string
	Cause     error
	Work      string // Work id
	Component string // "<alias>/<name>"
	Operation string // "discover" or "import"
}

// NewWarning builds a Warning for one component operating on one Work.
func NewWarning(token, work, component, operation, summary string) Warning {
	return Warning{Token: token, Work: work, Component: component, Operation: operation, Summary: summary}
}

// WithHint returns w with its interactive next-action hint set.
func (w Warning) WithHint(hint string) Warning {
	w.Hint = hint
	return w
}

// WithCause returns w carrying an internal cause for WORK_DEBUG output.
func (w Warning) WithCause(cause error) Warning {
	w.Cause = cause
	return w
}

// FormatWarning renders the single non-interactive stderr line
// "warning: <token>: <alias>/<name> (<operation>) for Work <id>: <summary>".
// A failure that spans several Works names none.
func FormatWarning(w Warning) string {
	if w.Work == "" {
		return fmt.Sprintf("warning: %s: %s (%s): %s", w.Token, w.Component, w.Operation, w.Summary)
	}
	return fmt.Sprintf("warning: %s: %s (%s) for Work %s: %s", w.Token, w.Component, w.Operation, w.Work, w.Summary)
}
