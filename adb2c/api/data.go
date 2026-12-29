package api

type (
	User struct {
		ID          string
		FirstName   string
		LastName    string
		DisplayName string
		Email       string
	}

	ScopedPrincipals struct {
		Scope      string
		Principals []Principal
	}

	Subject struct {
		ID     string
		Scopes []ScopedPrincipals
	}

	Principal struct {
		ID          string
		Type        string
		Name        string
		Description string
		Includes    []Principal
	}
)
