package gitprovider

// MergeRequestState represents the state of a merge request.
type MergeRequestState string

const (
	MRStateOpened MergeRequestState = "opened"
	MRStateMerged MergeRequestState = "merged"
	MRStateClosed MergeRequestState = "closed"
)

// MergeRequest represents a GitLab MR or GitHub PR.
type MergeRequest struct {
	// Provider is the provider name (gitlab or github).
	Provider string `json:"provider"`
	// RepoFullName is the repository full name.
	RepoFullName string `json:"repo_full_name"`
	// MRNumber is the MR IID (GitLab) or PR number (GitHub).
	MRNumber int `json:"mr_number"`
	// Title is the MR/PR title.
	Title string `json:"title"`
	// Description is the MR/PR description.
	Description string `json:"description,omitempty"`
	// Author is the author username.
	Author string `json:"author"`
	// SourceBranch is the source branch name.
	SourceBranch string `json:"source_branch"`
	// TargetBranch is the target branch name.
	TargetBranch string `json:"target_branch"`
	// HeadSHA is the latest commit SHA.
	HeadSHA string `json:"head_sha,omitempty"`
	// State is the MR/PR state (opened, merged, closed).
	State MergeRequestState `json:"state"`
	// ChangedFiles is the list of changed file paths.
	ChangedFiles []string `json:"changed_files,omitempty"`
	// WebURL is the web URL for the MR/PR.
	WebURL string `json:"web_url,omitempty"`
}

// Validate checks that required fields are set.
func (mr *MergeRequest) Validate() error {
	if mr.MRNumber <= 0 {
		return ErrInvalidMRNumber
	}
	if mr.RepoFullName == "" {
		return ErrMergeRequestNotFound
	}
	return nil
}

// IsOpen returns true if the MR is in opened state.
func (mr *MergeRequest) IsOpen() bool {
	return mr.State == MRStateOpened
}

// IsMerged returns true if the MR is merged.
func (mr *MergeRequest) IsMerged() bool {
	return mr.State == MRStateMerged
}

// IsClosed returns true if the MR is closed (not merged).
func (mr *MergeRequest) IsClosed() bool {
	return mr.State == MRStateClosed
}
