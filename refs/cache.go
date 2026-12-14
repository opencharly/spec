package refs

import (
	"os"
	"path/filepath"

	"github.com/opencharly/spec/storeroot"
)

// cache.go — the remote-repo cache LOCATION helpers. Pure path computation over the `repos`
// entry of the ONE cache root that storeroot resolves (D-STORE-1), shared by core (reconcile /
// the collection walk) and the refs fetch backend (candy/plugin-refs) that clones into these
// paths. RELOCATED from sdk/kit alongside the git primitives (#55 fabric-primitive extraction).

// RepoCacheDir returns the remote-repo cache directory. When the operator sets
// `CHARLY_REPO_CACHE`, its value is used VERBATIM as the repos directory — the variable's
// long-standing meaning. Kept by operator direction (2026-11-20): no CHARLY_ environment
// variable is dropped. When unset, the `repos` entry under the ONE cache root is used
// (D-STORE-1: `$XDG_CACHE_HOME/charly`, or its charly-only override `CHARLY_CACHE_HOME`,
// or the compatibility override `CHARLY_CACHE_DIR`, in that order).
//
// The override names the REPOS DIRECTORY, not the cache root: `CHARLY_REPO_CACHE` and the
// cache root's `repos` entry are alternatives, and the latter is used only when the former
// is unset. A relative value is used verbatim, exactly as before.
func RepoCacheDir() (string, error) {
	if dir := os.Getenv("CHARLY_REPO_CACHE"); dir != "" {
		return dir, nil
	}
	root, err := storeroot.Dir(storeroot.RootCache)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "repos"), nil
}

// RepoCachePath returns the cache path for a specific repo version.
// e.g. $XDG_CACHE_HOME/charly/repos/github.com/org/repo@v1.0.0/
//
// This is the WHOLE-PROJECT entry (fetchProject): the export carries every
// submodule the repo declares. A files-only export is a DIFFERENT entry — see
// repoFilesCachePath — because the two exports hold different content, and a
// cache key has to name what it holds.
func RepoCachePath(repoPath, version string) (string, error) {
	cacheDir, err := RepoCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cacheDir, repoPath+"@"+version), nil
}

// filesCacheDir is the SUBDIRECTORY holding the files-only exports, one level below
// RepoCacheDir. It is what makes a files-only entry a DIFFERENT cache key from the
// whole-project one, so neither fetch can ever be served the other's content and
// neither has to invalidate the other.
//
// A mode DIRECTORY, not a filename suffix — deliberately, and for a measured
// reason: the entry's BASENAME stays `<repoPath>@<version>`, which is the shape
// consumers read the source tag out of. plugin-marketplace's resolve.go ranks two
// sources publishing one identity by the CalVer at the END of Entity.SourceRoot
// (`@v<YYYY>.<DDD>.<HHMM>$`); a `.files` suffix on the basename made every fetched
// source unparseable, and an unparseable rank silently hands the identity to
// whichever twin still parsed. The dot prefix keeps the directory from ever
// colliding with a host directory name (`github.com`, `gitlab.com`, …).
const filesCacheDir = ".files"

// repoFilesCachePath returns the cache path for a repo version's FILES-ONLY
// export (fetchFiles).
// e.g. $XDG_CACHE_HOME/charly/repos/.files/github.com/org/repo@v1.0.0
func repoFilesCachePath(repoPath, version string) (string, error) {
	dir, err := RepoCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, filesCacheDir, repoPath+"@"+version), nil
}

// repoCachePathFor returns the cache entry a fetchMode publishes to: the
// whole-project path or the files-only one.
func repoCachePathFor(repoPath, version string, mode fetchMode) (string, error) {
	if mode == fetchFiles {
		return repoFilesCachePath(repoPath, version)
	}
	return RepoCachePath(repoPath, version)
}

// IsRepoCached reports whether a repo version is already in the cache AS A
// USABLE EXPORT — the directory exists, carries V2 provenance, AND every
// submodule it declares has content.
//
// It answers the WHOLE-PROJECT question only (fetchProject): the entry it judges
// is RepoCachePath's, the one a `--repo` drive reads. A files-only export is a
// different entry with a different, smaller contract (repoFilesCachePath), and
// its freshness is decided by its own fetch (repoCacheFreshMode) — never by this
// predicate, whose submodule requirement such an export could not satisfy by
// design.
//
// The completeness half is load-bearing for IMMUTABLE refs. EnsureRepoDownloaded
// short-circuits on `cached && !IsMutableRef(version)`, returning RepoCachePath
// directly and never entering DownloadRepo — so the repoCacheFreshMode completeness
// check cannot see a tag's cache at all. Directory-exists alone therefore pinned
// every incomplete TAG export permanently: a tag never moves, so nothing would
// ever re-fetch it. On the machine this was found, `charly@v2026.183.1359` held
// 0 of its 9 declared submodules and `charly@v2026.201.0706` held 1 of 10, both
// unrepairable for the life of the cache. Checking content here routes an
// incomplete export down the download branch instead, so tag and branch caches
// self-heal by the SAME predicate rather than one growing its own copy.
//
// The provenance half is what heals a POLLUTED cache. A v1 (legacy bare-commit)
// sidecar cannot certify its tree — the pre-cutover loader could rewrite the
// export in place (auto-migrating charly.yml to the consumer's schema CalVer) —
// so a legacy export is treated as not-cached and re-fetched once, restoring
// pristine content. This is network-free (a sidecar read), so the immutable-ref
// short-circuit still avoids a fetch on every healthy tag access.
func IsRepoCached(repoPath, version string) (bool, error) {
	cachePath, err := RepoCachePath(repoPath, version)
	if err != nil {
		return false, err
	}
	if _, statErr := os.Stat(cachePath); statErr != nil {
		if os.IsNotExist(statErr) {
			return false, nil
		}
		return false, statErr
	}
	return IsCertifiedExport(cachePath)
}

// IsCertifiedExport reports whether cachePath holds a repo export that can CERTIFY its own
// content — the ONE content-validity predicate for a resolved ref's materialization, shared by
// EVERY path that decides whether a cached export may be served (R3).
//
// An export is certified iff it is a directory AND carries v2 provenance
// (RepoCacheProvenance — the commit it was cloned from: its CONTENT identity, not its path) AND
// every submodule it declares has content on disk. Path existence alone is NOT validity: a
// wiped, half-populated or provenance-less export has a directory too, and serving it silently
// breaks the "content validity, never marker presence" invariant the resolved-ref identity
// rests on.
//
// Two paths previously answered this question with two DIFFERENT predicates on the SAME object:
// the immutable-ref fast path (IsRepoCached) asked for content, while the ref-resolution cache
// (GitClient.Download) asked only `os.Stat().IsDir()` — strictly weaker. A persisted resolution
// whose export had lost its provenance sidecar was therefore served for the whole TTL with ZERO
// upstream contact (measured live 2026-10-07: 0 `git ls-remote` calls, the `.ref` sidecar never
// restored, the content-invalid export served). One object, one predicate.
func IsCertifiedExport(cachePath string) (bool, error) {
	st, err := os.Stat(cachePath)
	if err != nil || !st.IsDir() {
		return false, nil
	}
	if _, ok := ReadRepoCacheProvenance(cachePath); !ok {
		return false, nil
	}
	return submodulesPopulated(cachePath)
}
