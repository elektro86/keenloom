package version

import "fmt"

var (
	Version   = "0.1.0-dev"
	Commit    = "none"
	BuildDate = "unknown"
	Branch    = ""
)

func UserAgent() string {
	return fmt.Sprintf("keenloom/%s", Version)
}
