package picker

import (
	"fmt"
	"strings"

	fzf "github.com/junegunn/fzf/src"
)

// Select opens an fzf picker and returns the ID from the selected row.
func Select(rows []string, executable string) (string, error) {
	options, err := fzf.ParseOptions(true, []string{
		"--delimiter=\t",
		"--with-nth=2..",
		"--nth=2",
		"--tiebreak=index",
		"--preview=" + shellQuote(executable) + " preview {1}",
		"--preview-window=right:60%:wrap",
	})
	if err != nil {
		return "", fmt.Errorf("configure fzf: %w", err)
	}

	input := make(chan string)
	selection := make(chan string, 1)
	options.Input = input
	options.Output = selection
	go func() {
		defer close(input)
		for _, row := range rows {
			input <- row
		}
	}()

	code, err := fzf.Run(options)
	if err != nil {
		return "", fmt.Errorf("run fzf: %w", err)
	}
	if code != fzf.ExitOk {
		return "", nil
	}
	id, _, _ := strings.Cut(<-selection, "\t")
	return id, nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
