// The spec module's CUE module. schema/ is ONE CUE package inside it, so a
// consumer (a plugin's own CUE module, or `cue` from this repo's root) can
// import the schema as a package instead of having its text concatenated.
//
// The language version is the one the cuelang.org/go library in go.mod speaks
// (`cue.LanguageVersion()`; TestFSDeclaresTheCueModule holds them equal): the
// in-process compile of the schema's text takes the library's own version, so a
// composing consumer evaluates the package under the same semantics.
module: "github.com/opencharly/spec"

language: {
	version: "v0.18.0"
}
