// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package collection declares a record type once and derives every common way
// to look at it: table, board, timeline, coverage matrix, record page, CSV,
// JSON and terminal output.
//
// An application writes one [Config]: how to identify a record and a typed list
// of fields. [Collection.Apply] then turns records plus a [Query] into a plain
// [Result] that any renderer can draw. The web renderer (appkit/ui/collectionview)
// and the terminal renderer (appkit/cli/collectionview) read the same Result, so
// a filter, a count or an export cannot disagree between them.
//
// A project declares its records with appkit/table, which makes the Config and
// whose names the compiler checks. This package is the engine below it.
//
// All view state lives in the Query, and a Query round-trips through a URL.
// Every view is therefore linkable, reloadable and usable without JavaScript.
//
// The package has no dependencies outside the standard library. It never reads
// storage, grants access or decides what a value means: the application supplies
// the records the current person may see, and owns their meaning.
package collection
