// verb.cue — the first-party check verbs, as DESIGN.cue writes them (D-VERB-6).

package schema

#Label:       =~"^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$"        // an external system's DNS label
#HeaderName:  =~"^[A-Za-z0-9-]+$"
#FileMode:    =~"^0[0-7]{3}$"
// A check's phase: what it observes (§16.5). `artifact`: the built artifact, in an instance that runs
// nothing; `ready`: a realized deployment, as the readiness condition its realization waits on
// (D-LAW-5); `deployment`: a realized deployment, once it is ready.
_phase: {artifact: {}, ready: {}, deployment: {}} @vocab(spec)
_phaseWord: [for w, _ in _phase {w}]
_scope: {system: {}, user: {}} @vocab(spec)
_scopeWord: [for w, _ in _scope {w}]
#ScopeWord: or(_scopeWord)
// a file observation's node type: the artifact phase can see the files an image carries
_fileType: {file: {}, directory: {}, symlink: {}} @vocab(spec)
_displayButton: {left: {}, right: {}, middle: {}} @vocab(spec)
_clipboardAction: {get: {}, set: {}, clear: {}} @vocab(spec)
_sessionAction: {start: {}, stop: {}, status: {}} @vocab(spec)
_fileTypeWord: [for w, _ in _fileType {w}]
_displayButtonWord: [for w, _ in _displayButton {w}]
_clipboardActionWord: [for w, _ in _clipboardAction {w}]
_sessionActionWord: [for w, _ in _sessionAction {w}]
_requestMethod: [#Word]: #NativeRow
_requestMethod: {get: {native: "GET"}, post: {native: "POST"}, put: {native: "PUT"}, delete: {native: "DELETE"}, head: {native: "HEAD"}} @vocab(spec)
_requestMethodWord: [for w, _ in _requestMethod {w}]
_bus: {session: {}, system: {}} @vocab(spec)
_busWord: [for w, _ in _bus {w}]
// D-VERB-7: each verb arm declares the phases it can observe, and the first is a check's phase
// unless the check writes another. Every fact verb observes the built artifact as well as a
// deployment, because the artifact's instance starts the init and services it declares; only a
// protocol verb is pinned to a deployment, its endpoint existing nowhere before realize.
#ArtifactPhase:   {phase: *"artifact" | or(_phaseWord)} // D-VERB-7
#DeploymentPhase: {phase: *"deployment" | "ready"}             // D-VERB-7
// M7 — every check verb and its input (§23), in the fact-verb and protocol-verb tables. A fact verb observes the state
// of the system its venue reaches; a protocol verb speaks one generic protocol to an endpoint.
#FactVerbAlt: {
	command:      {command!: #Text, #ArtifactPhase...}
	file:         {file!: #FileCheck, #ArtifactPhase...}
	package:      {package!: #PackageCheck, #ArtifactPhase...}
	service:      {service!: #ServiceCheck, #ArtifactPhase...}
	process:      {process!: #ProcessCheck, #ArtifactPhase...}
	port:         {port!: #PortCheck, #ArtifactPhase...}
	user:         {user!: #UserCheck, #ArtifactPhase...}
	group:        {group!: #GroupCheck, #ArtifactPhase...}
	mount:        {mount!: #MountCheck, #ArtifactPhase...}
	kernel_param: {kernel_param!: #KernelParamCheck, #ArtifactPhase...}
	dns:          {dns!: #DnsCheck, #ArtifactPhase...}
	interface:    {interface!: #InterfaceCheck, #ArtifactPhase...}
}
#ProtocolVerbAlt: {
	http:    {http!: #HttpCheck, #DeploymentPhase...}
	kube:    {kube!: #KubeCheck, #DeploymentPhase...}
	cdp:     {cdp!: #CdpCheck, #DeploymentPhase...}
	dbus:    {dbus!: #DbusCheck, #DeploymentPhase...}
	mcp:     {mcp!: #McpCheck, #DeploymentPhase...}
	display: {display!: #DisplayCheck, #DeploymentPhase...}
}
#VerbAlt: {#FactVerbAlt..., #ProtocolVerbAlt...} // D-VERB-6: a verb is a fact or a protocol, nothing else
#Verb: or([for _, a in #VerbAlt {a}])
#AddressAlt:    {one: #Matcher, list: [...#Matcher]} @go(-)
#AddressChecks: or([for _, a in #AddressAlt {a}]) @go(,type=[]Matcher) // one comparison or a list of required addresses; both read into a list (spec/union_types.go)
// The verb inputs (S1), one definition per verb, named #<Verb>Check; an operation table is
// #<Verb>CheckAlt (D-VERB-4). A fact verb's input is the thing it identifies, whether that thing is
// `present` (exists and is active: installed, running, mounted, resolvable, up, listening), and a
// matcher per attribute it observes (D-ROLE-5).
#PresenceFields: {present: *true | bool}
#FileCheck:        {path!: #AbsPath, #PresenceFields..., content?: #Matcher, mode?: #FileMode, owner?: #Name, group_of?: #Name, sha256?: #Matcher, size?: #Matcher, link_target?: #Matcher, filetype?: or(_fileTypeWord)}
#PackageCheck: {name!: #Package, #PresenceFields..., version?: #Matcher, package_map?: {[#Name]: #Package}, revision?: #Matcher, hash?: #Matcher} // an OS or a manager package
// `revision` and `hash` are a MANAGER package's own identity: a helm release's revision and the digest of
// the values it was rendered from. An OS package names neither.
// `package_map` is the per-OS name override the check resolves BEFORE reading the package, so one
// authored check spans operating systems whose package names differ (`openssh` here, `openssh-server` there).
#ServiceCheck:     {name!: #Name, #PresenceFields..., enabled?: bool, scope?: *"system" | or(_scopeWord), none_failed?: bool, ignore?: #NameSet}
#ProcessCheck:     {name!: #Text, #PresenceFields...}
#PortCheck:        {port!: #Port, host?: #Hostname, #PresenceFields..., reachable?: bool}
#UserCheck:        {name!: #Name, #PresenceFields..., uid?: #Count, gid?: #Count, group?: #NameSet, not_group?: #NameSet, home?: #AbsPath, shell?: #AbsPath, linger?: bool}
#GroupCheck:       {name!: #Name, #PresenceFields..., gid?: #Count, user?: #NameSet}
#MountCheck:       {path!: #AbsPath, #PresenceFields..., fstype?: #Matcher, writable?: bool, opt?: #TextSet, source?: #Text}
#KernelParamCheck: {name!: #Text, #PresenceFields..., value?: #Matcher}
#DnsCheck:         {name!: #Hostname, #PresenceFields..., address?: #AddressChecks, server?: #Text}
#InterfaceCheck:   {name!: #Name, #PresenceFields..., address?: #AddressChecks, mtu?: #Matcher}
// D-VERB-8: an http check reaches a URL, or a provided endpoint by its name: the endpoint form takes
// its scheme, host, port and path from that endpoint where the check runs, never from the author.
#HttpRequestFields: {
	request_method: *"get" | or(_requestMethodWord)
	status?:        int
	body?:          #Matcher
	header?:        {[#HeaderName]: #Matcher}
	request_body?:  #Text
	allow_insecure?: bool
	follow_redirect?: bool
	ca_file?:       #AbsPath
}
#HttpCheckAlt: {
	url:      {url!: #Url, #HttpRequestFields...}
	endpoint: {endpoint!: #Name, #HttpRequestFields...}
}
#HttpCheck: or([for _, a in #HttpCheckAlt {a}])
// D-VERB-4: one operation key per multi-operation verb; a wait is the `retry` modifier.
// D-VERB-4: the cluster check's operations are observations. A wait is the `retry` modifier and a
// transition is a run step; what remains is the node list, a pod list, any resource the API serves
// (an ingress, a storage pool, a service, a VirtualMachine, a DataVolume ...) and a raw read.
#KubeCheckAlt: {
	node:     {node!: #KubeCheckNode}
	pod:      {pod!: #KubeCheckPod}
	resource: {resource!: #KubeCheckResource}
	raw:      {raw!: #KubeCheckRaw}
}
#KubeCheck: or([for _, a in #KubeCheckAlt {a}])
#KubeCheckNode:     {count?: #Count}
#KubeCheckResource: {kind!: #Text, name!: #Text, namespace?: #Label, ready: *true | bool, value?: #Matcher}
#KubeCheckRaw:      {path!: #Text, value?: #Matcher}
#KubeCheckPod:      {namespace?: #Label}
#CdpCheckAlt: {
	status:     {status!: {}}
	tab:        {tab!: {}}
	open:       {open!: #CdpCheckOpen}
	text:       {text!: #CdpCheckText}
	screenshot: {screenshot!: #CdpCheckScreenshot}
	session:    {session!: #CdpCheckSession}
}
#CdpCheck: or([for _, a in #CdpCheckAlt {a}])
#CdpCheckText:       {url!: #Url}
#CdpCheckScreenshot: {url?: #Url}
#CdpCheckOpen:       {url!: #Url}
#CdpCheckSession:    {action!: *"start" | or(_sessionActionWord), fps?: #Count, tab?: #Text}
#DbusCheckAlt: {
	name:     {name!: #DbusCheckName}
	property: {property!: #DbusCheckProperty}
}
#DbusCheck: or([for _, a in #DbusCheckAlt {a}])
// `name` absent lists the bus's names; present asserts that name owns the bus (D-NAME-1).
#DbusCheckName:     {bus: *"session" | or(_busWord), name?: #Text}
#DbusCheckProperty: {bus: *"session" | or(_busWord), service!: #Text, path!: #AbsPath, interface!: #Text, name!: #Text}
#McpCheckAlt: {
	ping: {ping!: #McpCheckEndpoint}
	tool: {tool!: #McpCheckTool}
	call: {call!: #McpCheckCall}
}
#McpCheck: or([for _, a in #McpCheckAlt {a}])
#McpCheckEndpoint: {endpoint!: #Name}
// `name` absent lists the server's tools; present asserts that tool exists (D-NAME-1: a list-valued
// observation keeps its singular key).
#McpCheckTool: {endpoint!: #Name, name?: #Name}
#McpCheckCall: {endpoint!: #Name, tool!: #Name, config?: #Opaque} // S10: the tool's own input
// One observation of a screen, over whatever display transport the venue serves (VNC, SPICE, a
// compositor, an IP-KVM): its pixels or a window. A recording is `instrument`; a judgement about a
// screen is a `harness_check` whose `evidence` includes `display`.
// D-VERB-4: one operation key per arm. These are the operations authored documents dispatch
// through the display check; a compositor-specific operation stays with the compositor that owns it.
#DisplayCheckAlt: {
	status:     {status!: {}}
	screenshot: {screenshot!: #DisplayScreenshot}
	window:     {window!: #DisplayWindow}
	key:        {key!: #DisplayKey}
	type:       {type!: #DisplayText}
	click:      {click!: #DisplayPointer}
	mouse:      {mouse!: #DisplayPointer}
	focus:      {focus!: #DisplayTarget}
	close:      {close!: #DisplayTarget}
	minimize:   {minimize!: #DisplayTarget}
	clipboard:  {clipboard!: #DisplayClipboard}
	exec:       {exec!: #DisplayCommand}
	surface:    {surface!: #DisplaySurface}
	screen:     {screen!: #DisplayScreen}
}
#DisplayCheck: or([for _, a in #DisplayCheckAlt {a}])
#DisplayWindow:  {app_id?: #Text, title?: #Text}
#DisplayScreenshot: {
	artifact?:            #AbsPath
	artifact_min_bytes?:  #Count
	artifact_min_dimensions?: #Text
	artifact_not_uniform?:    bool
	artifact_contains_text?:  #Text
}
#DisplayKey:      {key!: #Text, combo?: #Text}
#DisplayText:     {text!: #Text}
#DisplayPointer:  {x!: int & >=0, y!: int & >=0, button?: or(_displayButtonWord)}
#DisplayTarget:   {target!: #Text}
#DisplayClipboard: {action!: *"get" | or(_clipboardActionWord), text?: #Text}
#DisplayCommand:  {command!: #Text}
// The compositor's own surfaces, named as CONCEPTS rather than as one compositor's operations: a
// layer-shell surface (a bar, a background, an overlay, a launcher) and an output. The operation
// that lists them is the compositor's; what the design asserts is the surface itself.
#DisplaySurface:  {name?: #Text, #PresenceFields..., width?: #Count, height?: #Count}
#DisplayScreen:   {name?: #Text, #PresenceFields..., width?: #Count, height?: #Count}
