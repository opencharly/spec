package schema

// #PluginResolution is the recorded resolution of a package-carried plugin (D-CORE-4, D-STORE-5).
// Its module and provided words are read from the plugin candy, not repeated in this record.
#PluginResolution: {repo!: #Repo, rev!: #Rev, tag!: #Release} @owner(core)
