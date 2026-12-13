// file.cue — the files a candy places, as DESIGN.cue writes them (D-IR-4).

package schema

#FileFields: {mode?: #FileMode, owner?: #Name, linux_capability?: #NameSet} @go(-)
#FileAlt: { // D-IR-4
	content:  {content!: string, #FileFields...}
	copy:     {copy!: #Text, #FileFields...}
	dir:      {dir!: true, #FileFields...}
	link:     {link!: #AbsPath, #FileFields...}
	download: {download!: #Download, #FileFields...}
	extract:  {extract!: #Download, #FileFields...}
} @go(-)
// gengotypes: hand-written File (spec/file.go)
#File: or([for _, a in #FileAlt {a}]) @go(-)
