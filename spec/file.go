package spec

// File is one entry of a candy's `file:`, keyed by its destination path (schema/file.cue). Exactly
// one source field is set, which the schema's arms enforce.
type File struct {
	Content  *string   `yaml:"content,omitempty" json:"content,omitempty"`
	Copy     string    `yaml:"copy,omitempty" json:"copy,omitempty"`
	Dir      bool      `yaml:"dir,omitempty" json:"dir,omitempty"`
	Link     string    `yaml:"link,omitempty" json:"link,omitempty"`
	Download *Download `yaml:"download,omitempty" json:"download,omitempty"`
	Extract  *Download `yaml:"extract,omitempty" json:"extract,omitempty"`

	Mode            string   `yaml:"mode,omitempty" json:"mode,omitempty"`
	Scope           string   `yaml:"scope,omitempty" json:"scope,omitempty"`
	Owner           string   `yaml:"owner,omitempty" json:"owner,omitempty"`
	LinuxCapability []string `yaml:"linux_capability,omitempty" json:"linux_capability,omitempty"`
}
