package protocol

import "list"
import roles "github.com/opencharly/spec/schema"

// D-PROTO-5: the methods `describe` lists for a key are methods of that key's role in the method
// table. The shape is schema's #DescribeOutput; this tightens each role's words to the methods of
// that role, which only the method table knows.
#DescribeReplyShape: roles.#DescribeOutput & {
	method: {for _, w in roles.pluginRoleWords {(w)?: {[roles.#KeyWord]: [...or(_roleMethod[w])] & list.UniqueItems()}}}
}
