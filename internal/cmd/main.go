package cmd

import (
	"fmt"
	"os"
)

func Main() int {
	root := newRootCmd(os.Args[1:])
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	return 0
}
