// zhist searches your zsh history in place, by directory and by repository.
package main

import (
	"os"

	"github.com/babarot/zsh-history/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
