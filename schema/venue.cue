package schema

import "list"

#Address:     =~"^\(_hostPattern):[0-9]+$" @owner(core)
#SecretFields: {secret?: #Name} @owner(secret)
#VenueAlt: {
	container: {container!: #VenueContainer}
	ssh:       {ssh!: #VenueSsh}
	shell:     {shell!: {}}
	kvm:       {kvm!: #VenueKvm}
	kube:      {kube!: #VenueKube}
	script:    {script!: {}} // D-VENUE-3
} @owner(core) @go(-)
#VenueContainer: {driver!: or(_subsystemDriver.pod), name!: #Text, namespace: *"default" | #Label, isolation?: or(_isolationWord)} @owner(core)
#VenueSsh:       {host!: #Hostname, port: *22 | #Port, user?: #Name, option?: {[#SshOption]: #Text}, #SecretFields...} @owner(core) // D-VENUE-4
#SshOption:      =~"^[A-Z][A-Za-z0-9]*$" @owner(core) // an ssh client option keyword (ssh_config(5)), passed as `-o <option>=<value>`
#VenueKvm:       {address!: #Address, #SecretFields...} @owner(core)
#VenueKube:      {context!: #Text, namespace: *"default" | #Label} @owner(core)
#VenueFields: {via?: #VenueOutput, access!: [...or(_accessWord)] & list.UniqueItems()} @owner(core)
// The resolved venues: every venue alternative with what it serves.
#VenueOutputAlt: {for k, a in #VenueAlt {(k): {a..., #VenueFields...}}} @owner(core) @go(-)
#VenueOutput: or([for _, a in #VenueOutputAlt {a}])
