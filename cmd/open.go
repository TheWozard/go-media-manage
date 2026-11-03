package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/spf13/cobra"
	"go-media-manage/internal/cache"
	"go-media-manage/internal/scanner"
	"go-media-manage/internal/scope"
)

var flagOpenSeason int

var openCmd = &cobra.Command{
	Use:   "open <directory>",
	Short: "Open the matched show or movie on TMDB in the browser",
	Long: `Reads matches.json from the directory and opens the TMDB page in the
default browser.

Pass --season to open the episode list for that season. Running against a
"Season N" directory selects that season automatically.`,
	Args: cobra.ExactArgs(1),
	RunE: runOpen,
}

func init() {
	openCmd.Flags().IntVarP(&flagOpenSeason, "season", "s", 0, "Open the episode list for this season")
	rootCmd.AddCommand(openCmd)
}

func runOpen(cmd *cobra.Command, args []string) error {
	dir, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}

	sc := scope.FromDir(dir)
	rootDir := sc.RootDir(dir)

	season, seasonSet := 0, false
	if cmd.Flags().Changed("season") {
		season, seasonSet = flagOpenSeason, true
	} else if n, ok := scanner.ParseSeasonDir(dir); ok {
		season, seasonSet = n, true
	}
	if seasonSet && season < 0 {
		return fmt.Errorf("season must be 0 or greater")
	}

	c, err := cache.New(rootDir)
	if err != nil {
		return err
	}
	entry, ok := c.Get()
	if !ok {
		return fmt.Errorf("no match cached for %s — run 'match' first", rootDir)
	}

	url, err := tmdbURL(entry, season, seasonSet)
	if err != nil {
		return err
	}

	fmt.Println(url)
	return openBrowser(url)
}

func tmdbURL(entry *cache.Entry, season int, seasonSet bool) (string, error) {
	const base = "https://www.themoviedb.org"
	switch entry.MediaType {
	case "tv":
		if entry.EpisodeGroupID != "" {
			// Local season numbers follow the episode group, not TMDB's standard
			// seasons, so the group page is the only meaningful target.
			if seasonSet {
				fmt.Fprintln(os.Stderr, "  note: show uses an episode group, opening the group page instead of a season")
			}
			return fmt.Sprintf("%s/tv/%d/episode_group/%s", base, entry.TMDBID, entry.EpisodeGroupID), nil
		}
		if seasonSet {
			return fmt.Sprintf("%s/tv/%d/season/%d", base, entry.TMDBID, season), nil
		}
		return fmt.Sprintf("%s/tv/%d", base, entry.TMDBID), nil
	case "movie":
		if seasonSet {
			return "", fmt.Errorf("--season is not valid for movies")
		}
		return fmt.Sprintf("%s/movie/%d", base, entry.TMDBID), nil
	case "list":
		if seasonSet {
			return "", fmt.Errorf("--season is not valid for lists")
		}
		return fmt.Sprintf("%s/list/%d", base, entry.ListID), nil
	default:
		return "", fmt.Errorf("unknown media type %q in cache", entry.MediaType)
	}
}

func openBrowser(url string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", url)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	if err := c.Start(); err != nil {
		return fmt.Errorf("opening browser: %w", err)
	}
	return nil
}
