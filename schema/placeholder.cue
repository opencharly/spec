package schema

// The placeholders of the shapes core composes from the registry (D-SCH-12). A plugin's definition uses
// the name; the composed document schema gives it its shape. This file declares nothing else, because
// the composer takes every definition of it for a placeholder.

// #PackageManager is the word of an operating system's package manager, such as `dnf`.
#PackageManager: #Word

// #DriverWord is the word of a driver.
#DriverWord: #Word

// #InnerCandyName is the name of a candy inside a candy.
#InnerCandyName: #Name
