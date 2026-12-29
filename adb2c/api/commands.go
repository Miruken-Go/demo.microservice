package api

type (
	// Subjects

	// CreateSubject creates a new Subject.
	CreateSubject struct {
		SubjectID string
	}
	SubjectCreated struct {
		SubjectID string
	}

	// Principals

	// AssignPrincipals assigns principals to a Subject.
	AssignPrincipals struct {
		SubjectID    string
		Scope        string
		PrincipalIDs []string
	}

	// RevokePrincipals removes principals from a Subject.
	RevokePrincipals struct {
		SubjectID    string
		Scope        string
		PrincipalIDs []string
	}

	// RemoveSubject removes a Subject.
	RemoveSubject struct {
		SubjectID string
	}

	// CreatePrincipal creates a new Principal.
	CreatePrincipal struct {
		Type        string
		Name        string
		Scope       string
		IncludedIDs []string
	}
	PrincipalCreated struct {
		PrincipalID string
	}

	// IncludePrincipals add principals to a Principal hierarchy.
	// Principal hierarchies simplify the management of principals.
	IncludePrincipals struct {
		PrincipalID string
		Scope       string
		IncludedIDs []string
	}

	// ExcludePrincipals removes principals from a Principal hierarchy.
	ExcludePrincipals struct {
		PrincipalID string
		Scope       string
		ExcludedIDs []string
	}

	// RemovePrincipal removes a Principal.
	RemovePrincipal struct {
		PrincipalID string
		Scope       string
	}
)
