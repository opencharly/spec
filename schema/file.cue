// file.cue — the files a candy places, as DESIGN.cue writes them (D-IR-4).

package schema

// D-IR-8: whose the file is: `scope`, or an `owner` by name, never both (D-VAL-33).
#FileFields: {mode?: #FileMode, scope?: #ScopeWord, owner?: #Account, linux_capability?: #NameSet} @go(-)
#FileAlt: { // D-IR-4
	content:  {content!: string, #FileFields...}
	copy:     {copy!: #RelPath, #FileFields...} // D-SCH-7
	dir:      {dir!: true, #FileFields...}
	link:     {link!: #AbsPath, #FileFields...}
	download: {download!: #Download, #FileFields...}
	extract:  {extract!: #Download, #FileFields...}
} @go(-)
// gengotypes: hand-written File (spec/file.go)
#File: or([for _, a in #FileAlt {a}]) @go(-)
