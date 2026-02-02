package gitprovider

import "time"

// Comment represents a comment on MR/PR.
type Comment struct {
	// Provider is the provider name (gitlab or github).
	Provider string `json:"provider"`
	// RepoFullName is the repository full name.
	RepoFullName string `json:"repo_full_name"`
	// MRNumber is the MR/PR number.
	MRNumber int `json:"mr_number"`
	// CommentID is the provider-assigned comment ID.
	CommentID string `json:"comment_id,omitempty"`
	// Body is the comment text content.
	Body string `json:"body"`
	// Path is the file path for line comments (optional).
	Path string `json:"path,omitempty"`
	// Line is the line number for line comments (optional).
	Line int `json:"line,omitempty"`
	// CreatedAt is the creation timestamp.
	CreatedAt time.Time `json:"created_at,omitempty"`
	// Author is the comment author username.
	Author string `json:"author,omitempty"`
}

// Validate checks that required fields are set.
func (c *Comment) Validate() error {
	if c.Body == "" {
		return ErrCommentBodyEmpty
	}
	if c.MRNumber <= 0 {
		return ErrInvalidMRNumber
	}
	return nil
}

// IsLineComment returns true if this is a line-level comment.
func (c *Comment) IsLineComment() bool {
	return c.Path != "" && c.Line > 0
}

// CreateCommentRequest represents a request to create a comment.
type CreateCommentRequest struct {
	// RepoFullName is the repository full name.
	RepoFullName string `json:"repo_full_name"`
	// MRNumber is the MR/PR number.
	MRNumber int `json:"mr_number"`
	// Body is the comment text content.
	Body string `json:"body"`
	// Path is the file path for line comments (optional).
	Path string `json:"path,omitempty"`
	// Line is the line number for line comments (optional).
	Line int `json:"line,omitempty"`
}

// UpdateCommentRequest represents a request to update a comment.
type UpdateCommentRequest struct {
	// RepoFullName is the repository full name.
	RepoFullName string `json:"repo_full_name"`
	// MRNumber is the MR/PR number.
	MRNumber int `json:"mr_number"`
	// CommentID is the comment ID to update.
	CommentID string `json:"comment_id"`
	// Body is the new comment text content.
	Body string `json:"body"`
}

// DeleteCommentRequest represents a request to delete a comment.
type DeleteCommentRequest struct {
	// RepoFullName is the repository full name.
	RepoFullName string `json:"repo_full_name"`
	// MRNumber is the MR/PR number.
	MRNumber int `json:"mr_number"`
	// CommentID is the comment ID to delete.
	CommentID string `json:"comment_id"`
}
