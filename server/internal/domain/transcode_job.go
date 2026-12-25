package domain

// ExclusionScope is what a transcode exclusion names.
type ExclusionScope string

const (
	ExcludeTitle      ExclusionScope = "TITLE"
	ExcludeRootFolder ExclusionScope = "ROOT_FOLDER"
)

func (ExclusionScope) Values() []ExclusionScope {
	return []ExclusionScope{ExcludeTitle, ExcludeRootFolder}
}

// OpenStates are the states of a job that hasn't finished.
var OpenStates = []JobState{
	JobStateQueued, JobStateOffered, JobStateLeased, JobStateFetching, JobStateEncoding, JobStateChecking,
	JobStateUploading, JobStateVerifying, JobStateVerified,
}

const TranscodePercent = 100
