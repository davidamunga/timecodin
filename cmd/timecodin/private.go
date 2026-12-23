package main

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/davidamunga/timecodin/internal/agenthook"
	"github.com/davidamunga/timecodin/internal/client"
)

// privateCmd keeps the names of chosen projects on this computer.
func privateCmd(args []string) error {
	usage := errors.New("usage: timecodin private [on [-name made-up-name] | off] [folder]")
	if len(args) == 0 {
		return listPrivate()
	}
	fs := flag.NewFlagSet("private "+args[0], flag.ExitOnError)
	name := fs.String("name", "", "what to call the project on the server, such as the name it has on your other computer (default: a made-up one)")
	if args[0] != "on" && args[0] != "off" {
		return usage
	}
	fs.Parse(args[1:])
	if fs.NArg() > 1 || (args[0] == "off" && *name != "") {
		return usage
	}
	dir, err := filepath.Abs(fs.Arg(0)) // the current folder when none is given
	if err != nil {
		return err
	}
	if args[0] == "off" {
		folder, err := client.MakePublic(dir)
		if err != nil {
			return err
		}
		if folder == "" {
			fmt.Printf("%s isn't in a private project.\n", dir)
			return nil
		}
		fmt.Printf("%s is no longer private. Its name, branches and file names are sent again from now on.\n", folder)
		return nil
	}
	_, before, err := client.PrivateFolder(dir)
	if err != nil {
		return err
	}
	project, madeUp, err := client.MakePrivate(dir, *name)
	if err != nil {
		return err
	}
	if before == "" {
		for _, q := range []string{client.QueuePath(), agenthook.QueuePath()} {
			if err := client.HideQueued(q, project, madeUp); err != nil {
				return fmt.Errorf("%s is private now, but what waits to be sent in %s may still name it: %w", project, q, err)
			}
		}
	}
	fmt.Printf("%s is private. The server knows it as %s, without its branches and file names.\n", project, madeUp)
	if before == "" {
		fmt.Println("Time that was sent before keeps the real name.")
	}
	return nil
}

func listPrivate() error {
	p, err := client.PrivateProjects()
	if err != nil {
		return err
	}
	if len(p) == 0 {
		fmt.Println("No project is private. To make one private, run `timecodin private on` in its folder.")
		return nil
	}
	for _, folder := range slices.Sorted(maps.Keys(p)) {
		gone := ""
		if _, err := os.Stat(folder); err != nil {
			gone = "  (not there: if you moved it, run `timecodin private on` in its new folder)"
		}
		fmt.Printf("%s  %s%s\n", p[folder], folder, gone)
	}
	return nil
}
