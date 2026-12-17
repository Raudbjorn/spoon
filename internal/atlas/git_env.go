package atlas

import "os"

func sanitizedGitEnv() []string {
	out := make([]string, 0, len(os.Environ())+4)
	for _, entry := range os.Environ() {
		if len(entry) >= 4 && entry[:4] == "GIT_" {
			continue
		}
		out = append(out, entry)
	}
	return append(out,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSCOPE=1",
		"GIT_TERMINAL_PROMPT=0",
	)
}
