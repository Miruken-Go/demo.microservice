package graph

// Config is the configuration for the azure credentials.
type Config struct {
	ClientSecret []struct {
		ID     string
		Secret string
	}
}
