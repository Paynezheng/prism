package gitprovider

// Repository represents a repository in the provider and its local clone path.
type Repository struct {
	// Provider is the provider name (gitlab or github).
	Provider string `json:"provider"`
	// ProjectID is the GitLab project ID or GitHub repo ID.
	ProjectID string `json:"project_id"`
	// FullName is the repository full name (group/name or owner/name).
	FullName string `json:"full_name"`
	// CloneURL is the HTTPS clone URL.
	CloneURL string `json:"clone_url"`
	// DefaultBranch is the default branch name.
	DefaultBranch string `json:"default_branch,omitempty"`
	// LocalPath is the local filesystem path where the repo is cloned.
	LocalPath string `json:"local_path,omitempty"`
	// WebURL is the web URL for the repository.
	WebURL string `json:"web_url,omitempty"`
}

// Validate checks that required fields are set.
func (r *Repository) Validate() error {
	if r.Provider == "" {
		return ErrMissingProviderName
	}
	if r.ProjectID == "" {
		return ErrRepositoryNotFound
	}
	if r.FullName == "" {
		return ErrRepositoryNotFound
	}
	if r.CloneURL == "" {
		return ErrCloneURLRequired
	}
	return nil
}
