package schema

// Shared package vocabulary: the registry table classifies each manager's phase.
// DESIGN.cue owns the registry rows; @vocab(spec) declares the compiled projection here.
_managerTime: {build: {}, apply: {}} @vocab(spec)
_managerTimeWord: [for w, _ in _managerTime {w}]
#ManagerRow: {time!: or(_managerTimeWord)} @owner(core) @go(-)
_manager: [#Word]: #ManagerRow
_manager: {
 npm:     {time: "build"}
 cargo:   {time: "build"}
 pip:     {time: "build"}
 aur:     {time: "build"}
 flatpak: {time: "build"}
 pixi:    {time: "build"}
 mise:    {time: "build"}
 helm:    {time: "apply"}
} @vocab(spec)
_managerWord: [for w, _ in _manager {w}]
#ManagerLocator: =~"^[a-z][a-z0-9_]*:[^ ]+$" @owner(spec) // D-IR-7: whether the manager has a builder is checked at load
#PackageAlt: {os: #OsPackage, locator: #ManagerLocator} @owner(candy) @go(-)
#Package: or([for _, a in #PackageAlt {a}])
#PackageEntryAlt: {name: #Package, managed: #ManagedPackage} @owner(candy) @go(-)
#PackageSet: [...or([for _, a in #PackageEntryAlt {a}])] @go(,type=[]PackageEntry) // D-CANDY-2: names, never a map
#ManagedPackage: {name!: #ManagerLocator @go(Name,type=string), #ManagerPackage...} @owner(candy)
#ManagerPackage: {config?: #Opaque @go(Config,type=*map[string]any)} @owner(candy) // S10
#PackageRepo: {url!: #Url, gpgkey?: #Url} @owner(candy)

// #Content is shared by the candy itself and each named OS override (DESIGN §16.1).
#Content: {
	package?:      #PackageSet @go(Package,type=[]PackageEntry)
	_packageName: {for i, e in *package | [] {if (e & string) != _|_ {(e): i}, if (e & string) == _|_ {(e.name): i}}} // each name once
	package_repo?: {[#Name]: #PackageRepo} @go(PackageRepo,type=map[string]PackageRepo)
	file?:         {[#AbsPath]: #File} @go(File,type=map[string]File)
	path_append?:  [...#AbsPath] @go(PathAppend,type=[]string)
	var?:          {[=~"^[A-Z_][A-Z0-9_]*$" & !~"^(HOME|USER|UID|GID|ARCH|BUILD_ARCH)$"]: string} @go(Vars,type=map[string]string) // D-SCH-7: never a name charly supplies
	service?:      {[#Name]: #Service} @go(Service,type=map[string]Service)
	user?:         {[#Name]: #User} @go(User,type=map[string]User)
	mount?:        {[#Name]: #MountPoint} @go(Mount,type=map[string]MountPoint)
	export?:       {[#Name]: #Export} @go(Export,type=map[string]Export)
} @owner(candy)

#Export: {path!: #AbsPath, mode?: #FileMode} @owner(candy)

// #Alias — the command a host alias runs inside the deployment; absent, the alias's own name (D-CANDY-12).
#Alias: {command?: #Name} @owner(candy)
