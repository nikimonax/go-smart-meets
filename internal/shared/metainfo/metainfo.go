package metainfo

import "fmt"

const AppName = "smart-meets"

var (
	BuildVersion = "N/A"
	BuildDate    = "N/A"
	BuildCommit  = "N/A"
)

func Version() string {
	return fmt.Sprintf("%s %s (built %s, commit %s)", AppName, BuildVersion, BuildDate, BuildCommit)
}
