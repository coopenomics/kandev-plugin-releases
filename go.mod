module github.com/coopenomics/kandev-plugin-releases

go 1.26.0

require (
	github.com/kdlbs/kandev/pluginsdk v0.0.0
	golang.org/x/net v0.39.0
	modernc.org/sqlite v1.34.5
)

replace github.com/kdlbs/kandev/pluginsdk => ../conveyor/pluginsdk
