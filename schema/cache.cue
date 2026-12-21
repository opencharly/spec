package schema

// cache.cue — the `cache:` kind: LOCAL cache status persisted in the per-host
// charly.yml ($XDG_CONFIG_HOME/charly/charly.yml).
//
// The per-host config is the SINGLE home for local system state — deployments
// (`deploy:`), install records (`ledger:`), local system info (`system:`), and
// cache status (`cache:`) — so the git metadata cache the loader resolves
// @github refs with lives HERE, not in ad-hoc JSON files under
// $XDG_CACHE_HOME/charly/repos (git-cache.json / latest-tags.json, both deleted by the
// GitClient cutover). One file, one schema, one validation path.

// #CacheConfig is the top-level `cache:` block. `git` holds the git metadata
// cache; future caches (image layers, check runs) add their own sub-key.
#CacheConfig: {
	git?: #GitCache @go(Git)
}

// #GitCache is the git metadata cache: latest tags and HEAD branches. Each entry
// records the value and when it was resolved (RFC3339): an entry is the answer until a refresh
// replaces it (D-STORE-5), and between two writers the later resolution wins.
//
// There is no resolved-ref map beside these: a resolved ref's durable
// record is its export's own v2 provenance sidecar (`refs.RepoCacheProvenance`), which
// names the commit it was cloned from — its CONTENT identity. Do not reintroduce a persisted
// resolution key here: the export is the record.
#GitCache: {
	bypass?:          bool                   @go(Bypass)
	latest_tags?:      {[string]: #GitCacheEntry} @go(LatestTags)
	head_branch?:      {[string]: #GitCacheEntry} @go(HeadBranch) // each repository's HEAD branch, git's "default branch" (D-DEF-1, D-NAME-3)
}

// #GitCacheEntry is one cached git answer: the value plus the resolution time.
#GitCacheEntry: {
	value!:    string
	resolved!: string
}
