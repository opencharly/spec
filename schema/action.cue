// action.cue is the signed action vocabulary and payload for ordered IR.
// DESIGN §14.4, D-IR-1 and D-IR-2.

package schema

#ActionAlt: {
	package:      {package!: #ActionPackage, #ActionFields...}
	package_repo: {package_repo!: #ActionPackageRepo, #ActionFields...}
	file:         {file!: #ActionFile, #ActionFields...}
	service:      {service!: #ActionService, #ActionFields...}
	user:         {user!: #ActionUser, #ActionFields...}
	env:          {env!: #ActionEnv, #ActionFields...}
	command:      {command!: #ActionCommand, #ActionFields...}
} @owner(spec)
#ActionFields: {scope: *"system" | or(_scopeWord)} @owner(spec)
#Action: or([for _, a in #ActionAlt {a}])
#ActionPackage:     {name!: #Package, #ManagerPackage...} @owner(spec)
#ActionPackageRepo: {name!: #Name, #PackageRepo...} @owner(spec)
#FileEffectAlt: { // D-IR-9
	content:  #FileAlt.content
	copy:     {copy!: #Digest, #FileFields...}
	dir:      #FileAlt.dir
	link:     #FileAlt.link
	download: #FileAlt.download
	extract:  #FileAlt.extract
} @owner(spec)
#FileEffect: or([for _, a in #FileEffectAlt {a}])
// Keep the full embedded file union in the Go projection. The CUE constraint is unchanged.
#ActionFile:        {path!: #AbsPath, #FileEffect...} @owner(spec) @go(ActionFile,type=map[string]any)
#ActionService:     {name!: #Name, #Service...} @owner(spec)
#ActionUser:        {name!: #Name, #User...} @owner(spec)
#ActionEnv:         {name!: #EnvName, value!: #InitNeutral, append: *false | bool} @owner(spec) // `append`: after what the variable holds
#ActionCommand:     {command!: #Text, guard!: #Guard, run_as?: #Account} @owner(spec)
