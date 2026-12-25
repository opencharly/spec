package schema

// The placeholders of the shapes core composes from the registry (D-SCH-12). A plugin's definition uses
// the name; the composed document schema gives it its shape. This file declares nothing else, because
// the composer takes every definition of it for a placeholder.

// #PackageManager is the word of an operating system's package manager, such as `dnf`.
#PackageManager: #Word

// #DriverWord is the word of a driver.
#DriverWord: #Word

// #InnerCandyName is the name of a candy inside a candy. It stands beside the fields of a candy, so it
// matches no name: one that matched every name would demand a candy in each of those fields.
#InnerCandyName: #Name & =~"^$"

// #Need, #Use and #Provide are what a node needs, can use and gives, one entry per capability type.
#Need:    #Opaque
#Use:     #Opaque
#Provide: #Opaque

// #Step is one entry of a `step:` list, #LabelStep one an artifact carries, and #DeploymentStep one
// of a deployment's.
#Step:           #Opaque @go(-)
#LabelStep:      #Opaque @go(-)
#DeploymentStep: #Opaque @go(-)

// #BuildManager is the word of a manager that runs while a box is built, such as `pixi`.
#BuildManager: #Word @go(-)
