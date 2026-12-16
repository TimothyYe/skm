// Package completions embeds the shell completion scripts, so the files shipped
// in release archives and the output of `skm completion` are the same.
package completions

import _ "embed"

//go:embed skm.bash
var Bash string

//go:embed skm.zsh
var Zsh string

//go:embed skm.fish
var Fish string
