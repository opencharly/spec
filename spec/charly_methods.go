// Pure structural methods on the generated/aliased spec types, relocated here
// from package main by the CUE-single-source cutover (WF-B THE REPOINT). A method
// on an aliased type (e.g. type BoxConfig = spec.Box in package main) cannot be
// declared in package main — the type is foreign — so every method that touches
// ONLY the type's own fields + the stdlib lives here, beside the type it acts on.
// Methods that reach package-main internals (VerbCatalog, Phase/Venue, EmitOpts,
// the readiness/preempt consts, …) stay in package main as free functions taking
// a *spec.X — they are NOT here. STANDALONE: this package imports nothing from
// package main.
package spec

import (
	"time"
)

// ---------------------------------------------------------------------------
// Op — structural verb vocabulary (Kind / verbsSet / StringFields). The check
// SEMANTICS (EffectiveDo / EffectiveContexts / InContext / ExpandVars) consult
// package-main's VerbCatalog and stay free functions in main.
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Box (BoxConfig)
// ---------------------------------------------------------------------------

// IsEnabled reports whether the box is enabled (default true when unset).
func (ic *Box) IsEnabled() bool {
	if ic.Enabled == nil {
		return true
	}
	return *ic.Enabled
}

// HasBaseFromConflict reports whether the box authored BOTH base: and from:.
func (ic *Box) HasBaseFromConflict() bool {
	return ic.From != "" && ic.Base != ""
}

// ---------------------------------------------------------------------------
// Builder (BuilderDef)
// ---------------------------------------------------------------------------

// IsBootstrap reports whether the builder is a bootstrap builder.
func (b *Builder) IsBootstrap() bool {
	if b == nil {
		return false
	}
	return b.Kind == "bootstrap"
}

// ---------------------------------------------------------------------------
// Distro (DistroDef — the build vocabulary distro)
// ---------------------------------------------------------------------------

// PrimaryFormat returns the distro's primary package format: the deterministic first of its
// formats, every one of which is an OS package format (a build-time manager such as aur is a
// builder, never a distro format — opencharly/sdk#608).
// Shares the selection core with the *ResolvedDistro twin (spec/distro_methods.go).
func (d *Distro) PrimaryFormat() string {
	if d == nil {
		return ""
	}
	return primaryFormat(d.Format)
}

// LocalPkgFormat picks the format whose local_pkg block drives the charly
// package INSTALL (the download leg): the caller's primary format, then the
// distro's own PrimaryFormat, then any localpkg-capable format (deterministic).
// Shares the selection core with the *ResolvedDistro twin (spec/distro_methods.go).
func (d *Distro) LocalPkgFormat(primaryFormat string) (string, *LocalPkg) {
	if d == nil {
		return "", nil
	}
	return localPkgFormat(d.Format, primaryFormat)
}

// ---------------------------------------------------------------------------
// EphemeralLifetime
// ---------------------------------------------------------------------------

// EffectiveTTL returns the configured TTL, or the 1h default.
func (e *EphemeralLifetime) EffectiveTTL() time.Duration {
	if e == nil {
		return 0
	}
	if e.TTL == "" {
		return time.Hour
	}
	d, err := time.ParseDuration(e.TTL)
	if err != nil || d <= 0 {
		return time.Hour
	}
	return d
}

// EffectiveNamingPattern returns the configured naming pattern, or the default.
func (e *EphemeralLifetime) EffectiveNamingPattern() string {
	if e == nil || e.NamingPattern == "" {
		return "{{.Source}}-eph-{{.UUID6}}"
	}
	return e.NamingPattern
}

// ---------------------------------------------------------------------------
// Iterate (IterateConfig) — NotesEnabled is pure; EffectiveMCPEndpoint reaches
// a package-main default and stays a free function there.
// ---------------------------------------------------------------------------

// NotesEnabled reports whether the iteration NOTES.md memory is on (default on).
func (i *Iterate) NotesEnabled() bool {
	if i == nil || i.Note == nil {
		return true
	}
	return *i.Note
}

// ---------------------------------------------------------------------------
// Resource (ResourceDef)
// ---------------------------------------------------------------------------

// HasSelector reports whether the resource carries a GPU selector.
func (r *Resource) HasSelector() bool {
	return r != nil && r.Gpu != nil
}

// ---------------------------------------------------------------------------
// Service
// ---------------------------------------------------------------------------

// EffectiveScope returns the service scope: the schema's default, "system", when it is unset.
func (e *Service) EffectiveScope() string {
	if e == nil || e.Scope == "" {
		return "system"
	}
	return e.Scope
}

// EffectiveRestart returns the service's restart policy: the schema's default, "always", when it is unset.
func (e *Service) EffectiveRestart() string {
	if e == nil || e.Restart == "" {
		return "always"
	}
	return e.Restart
}

// ---------------------------------------------------------------------------
// Deploy (DeployNode) — the pure tree/classification predicates. WalkPreOrder /
// WalkPostOrder reach package-main's sortedNestedKeys and stay free functions.
// ---------------------------------------------------------------------------

// IsDisposable reports whether the deploy is safe to destroy + rebuild.
func (c Deploy) IsDisposable() bool {
	return (c.Disposable != nil && *c.Disposable) || c.IsEphemeral()
}

// IsEphemeral reports whether this deploy is marked ephemeral.
func (c Deploy) IsEphemeral() bool {
	return c.Ephemeral != nil
}

// IsPreemptible reports whether this deploy holds a preemptible exclusive
// resource (graceful-stop side).
func (c Deploy) IsPreemptible() bool {
	return c.Preemptible != nil && len(c.Preemptible.Holds) > 0
}

// PreemptionHolds returns the exclusive-resource token(s) this deploy occupies.
func (c Deploy) PreemptionHolds() []string {
	if c.Preemptible == nil {
		return nil
	}
	return c.Preemptible.Holds
}

// RequiredExclusive returns the exclusive-resource token(s) this deploy claims.
func (c Deploy) RequiredExclusive() []string {
	return c.RequiresExclusive
}

// RequiredShared returns the shared-mode resource token(s) this deploy claims.
func (c Deploy) RequiredShared() []string {
	return c.RequiresShared
}

// LifecycleTag returns the deploy's lifecycle tag.
func (c Deploy) LifecycleTag() string {
	return c.Lifecycle
}

// ---------------------------------------------------------------------------
// Shell (ShellConfig) — ByShell synthesizes the per-shell map from the
// explicit bash/zsh/fish/sh pointers (the former custom-unmarshal map). A
// non-nil per-shell pointer = that shell was authored. (The former sibling
// DeployShellOverlay method was retired with the field itself — the
// validation-correctness batch's deploy-scope `shell:` overlay removal: it
// had zero live consumer.)
// ---------------------------------------------------------------------------

func shellMap(bash, zsh, fish, sh *ShellSpec) map[string]*ShellSpec {
	out := map[string]*ShellSpec{}
	if bash != nil {
		out["bash"] = bash
	}
	if zsh != nil {
		out["zsh"] = zsh
	}
	if fish != nil {
		out["fish"] = fish
	}
	if sh != nil {
		out["sh"] = sh
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ByShell returns the per-shell overlay map (nil when none authored).
func (s *Shell) ByShell() map[string]*ShellSpec {
	if s == nil {
		return nil
	}
	return shellMap(s.Bash, s.Zsh, s.Fish, s.Sh)
}
