package schema

import (
 packageList "list"
 packageStrings "strings"
)

// The package content manager vocabulary mirrors DESIGN's manager rows, not
// the OS's package_manager or the display manager vocabulary.
_contentManager: {
 npm: {}
 cargo: {}
 pip: {}
 aur: {}
 flatpak: {}
 pixi: {}
 mise: {}
 helm: {}
} @vocab(spec)
_contentManagerWord: [for w, _ in _contentManager {w}]
#ContentManagerLocator: =~"^(\(packageStrings.Join(_contentManagerWord, "|"))):[^ ]+$" @go(-)
#ContentPackage: #OsPackage | #ContentManagerLocator @go(-)
#PackageEntryAlt: {name: #ContentPackage, managed: #ManagedPackage} @go(-)
#PackageSet: [...or([for _, a in #PackageEntryAlt {a}])] & packageList.UniqueItems() @go(-)
#ManagedPackage: {name!: #ContentManagerLocator @go(Name,type=string), #ManagerPackage...}
#ManagerPackage: {config?: #Opaque @go(Config,type=*map[string]any)}
#PackageRepo: {url!: #Url, gpgkey?: #Url}


// #Content is shared by the candy itself and each named OS override (DESIGN §16.1).
#Content: {
	package?:      #PackageSet @go(Package,type=[]PackageEntry)
	package_repo?: {[#Name]: #PackageRepo} @go(PackageRepo,type=map[string]PackageRepo)
	file?:         {[#AbsPath]: #File} @go(File,type=map[string]File)
	path_append?:  [...#AbsPath] @go(PathAppend,type=[]string)
	var?:          {[=~"^[A-Z_][A-Z0-9_]*$"]: string} @go(Vars,type=map[string]string)
	service?:      {[#Name]: #Service} @go(Service,type=map[string]Service)
	user?:         {[#Name]: #User} @go(User,type=map[string]User)
	mount?:        {[#Name]: #MountPoint} @go(Mount,type=map[string]MountPoint)
	export?:       {[#Name]: #Export} @go(Export,type=map[string]Export)
}

#Export: {path!: #AbsPath, mode?: #FileMode}
