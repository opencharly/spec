package schema

// #DeployConfig is the persisted per-host deployment document
// ($XDG_CONFIG_HOME/charly/charly.yml): only runtime/deployment fields, never build-time ones.
// Every target kind lives under the flat `deploy:` map (D-DOC-2); `provides` carries the resolved
// provides library, `sidecar` the sidecar-template bodies as opaque payloads (the kernel reads no
// field of them), `cache`/`ledger`/`system`/`clean` the per-host local state, and `port_range` the
// range derived and `auto` publications are leased from (D-PUB-3).
#DeployConfig: {
	provides?:   #ProvidesConfig  @go(,type=*ProvidesConfig)
	deploy:      {[string]: #Deploy} @go(,type=map[string]Deploy)
	sidecar?:    {[string]: #Sidecar} @go(,type=map[string]RawBody)
	cache?:      #CacheConfig     @go(,type=*CacheConfig)
	ledger?:     #LedgerConfig    @go(,type=*LedgerConfig)
	system?:     #SystemInfo      @go(,type=*SystemInfo)
	clean?:      #CleanSection    @go(,type=*CleanSection)
	port_range?: #PortRange       @go(PortRange,type=*PortRange)
}
