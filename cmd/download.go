package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"
)

var flagDLSeason int

var downloadCmd = &cobra.Command{
	Use:   "download <playlist-url> [directory]",
	Short: "Download a YouTube playlist at the best video and audio quality",
	Long: `Downloads every video in a playlist with yt-dlp, picking the best video
and best audio streams and merging them into MKV. Files go to the given
directory, or the current directory if none is given, named by playlist
position:

  S01E03 - <title> [<video id>].mkv

This matches the names written by 'gmm sponsorblock'. Files that already
exist are skipped, so an interrupted download can be resumed by running the
command again.

Requires yt-dlp and ffmpeg on PATH.`,
	Args: cobra.RangeArgs(1, 2),
	RunE: runDownload,
}

func init() {
	downloadCmd.Flags().IntVarP(&flagDLSeason, "season", "s", 1, "Season number used in file names")
	rootCmd.AddCommand(downloadCmd)
}

func runDownload(cmd *cobra.Command, args []string) error {
	dir := "."
	if len(args) == 2 {
		dir = args[1]
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	for _, bin := range []string{"yt-dlp", "ffmpeg"} {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("%s not found on PATH", bin)
		}
	}

	template := fmt.Sprintf("S%02dE%%(playlist_index)02d - %%(title)s [%%(id)s].%%(ext)s", flagDLSeason)
	yt := exec.Command("yt-dlp",
		"--yes-playlist",
		"-f", "bestvideo*+bestaudio/best",
		"--merge-output-format", "mkv",
		"-P", dir,
		"-o", template,
		args[0],
	)
	yt.Stdin = os.Stdin
	yt.Stdout = os.Stdout
	yt.Stderr = os.Stderr

	fmt.Printf("Downloading to %s\n", dir)
	if err := yt.Run(); err != nil {
		return fmt.Errorf("yt-dlp: %w", err)
	}
	return nil
}
