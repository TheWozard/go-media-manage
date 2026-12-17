package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"go-media-manage/internal/version"
)

var rootCmd = &cobra.Command{
	Use:   "gmm",
	Short: "CLI media manager — fetch metadata and artwork from TMDB",
	Long: `go-media-manage scans a directory for video files, matches them against
TMDB, and writes Jellyfin-compatible NFO files and artwork (poster, backdrop, thumbs).`,
	Version: version.Version,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// dirArg returns the absolute path of the optional directory in args, defaulting
// to the current directory.
func dirArg(args []string) (string, error) {
	if len(args) == 0 {
		return filepath.Abs(".")
	}
	return filepath.Abs(args[0])
}
