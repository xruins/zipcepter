package extractor

// BehaviourOnConversionFailure is an alias to use enum,
// to define behaviour when conversion command failed.
type BehaviourOnConversionFailure int64

// BehaviourForConflict is an alias to use enum,
// to define behaviour when destination file already exists.
type BehaviourForConflict int64

const (
	// BehaviourOnConversionFailureExtractOriginal is an enum to extract original file of archives on error.
	BehaviourOnConversionFailureExtractOriginal = iota
	// BehaviourOnConversionFailureAbort is an enum to abort extraction entirely on error.
	BehaviourOnConversionFailureAbort
	// BehaviourOnConversionFailureDiscard is an enum to discard the file of archives on error.
	BehaviourOnConversionFailureDiscard
)
const (
	// BehaviourForConflictIgnore is an enum to do nothing when destination file already exists.
	BehaviourForConflictIgnore = iota
	// BehaviourForConflictOverWrite is an enum to overwrite when destination file already exists.
	BehaviourForConflictOverWrite
	// BehaviourForConflictAbort is an enum to abort extraction entirely when destination file already exists.
	BehaviourForConflictAbort
)

// BehaviourOnConversionFailureMap is the map to convert string into BehaviourOnConversionFailure.
var BehaviourOnConversionFailureMap = map[string]BehaviourOnConversionFailure{
	"keep":    BehaviourOnConversionFailureExtractOriginal,
	"abort":   BehaviourOnConversionFailureAbort,
	"discard": BehaviourOnConversionFailureDiscard,
	"":        BehaviourOnConversionFailureExtractOriginal,
}

// BehaviourForConflictMap is the map to convert string into BehaviourForConflict.
var BehaviourForConflictMap = map[string]BehaviourForConflict{
	"ignore":    BehaviourForConflictIgnore,
	"overwrite": BehaviourForConflictOverWrite,
	"abort":     BehaviourForConflictAbort,
	"":          BehaviourForConflictIgnore,
}
