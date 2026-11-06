package cmd

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"go-media-manage/internal/sponsorblock"
)

var (
	flagSBOutput     string
	flagSBSeason     int
	flagSBCategories []string
	flagSBForce      bool
)

var sponsorblockCmd = &cobra.Command{
	Use:   "sponsorblock <playlist-url>",
	Short: "Download SponsorBlock segments as a CSV for each video in a YouTube playlist",
	Long: `Lists a YouTube playlist with yt-dlp and fetches the SponsorBlock skip
segments for each video. One CSV is written per video, named by its position
in the playlist:

  S01E03 - <title> [<video id>].csv

Each row is start,end,category with times in seconds, which LosslessCut can
import as segments (File > Import project > CSV). Videos with no segments
get no file.

Requires yt-dlp on PATH.`,
	Args: cobra.ExactArgs(1),
	RunE: runSponsorblock,
}

func init() {
	sponsorblockCmd.Flags().StringVarP(&flagSBOutput, "output", "o", ".", "Directory to write CSV files to")
	sponsorblockCmd.Flags().IntVarP(&flagSBSeason, "season", "s", 1, "Season number used in file names")
	sponsorblockCmd.Flags().StringSliceVarP(&flagSBCategories, "categories", "c", sponsorblock.DefaultCategories,
		"SponsorBlock categories to fetch (sponsor, selfpromo, interaction, intro, outro, preview, filler, music_offtopic)")
	sponsorblockCmd.Flags().BoolVarP(&flagSBForce, "force", "f", false, "Overwrite existing CSV files")
	rootCmd.AddCommand(sponsorblockCmd)
}

type playlistEntry struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func runSponsorblock(cmd *cobra.Command, args []string) error {
	entries, title, err := listPlaylist(args[0])
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("playlist has no videos")
	}
	if err := os.MkdirAll(flagSBOutput, 0o755); err != nil {
		return err
	}

	fmt.Printf("Playlist: %s (%d videos)\n", title, len(entries))

	client := sponsorblock.New()
	var written, empty, skipped, failed int
	for i, e := range entries {
		episode := i + 1
		name := fmt.Sprintf("S%02dE%02d - %s [%s].csv", flagSBSeason, episode, safeName(e.Title), e.ID)
		path := filepath.Join(flagSBOutput, name)

		if !flagSBForce {
			if _, err := os.Stat(path); err == nil {
				skipped++
				continue
			}
		}

		if i > 0 {
			time.Sleep(200 * time.Millisecond) // stay polite to the public API
		}
		segs, err := client.Segments(e.ID, flagSBCategories)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  E%02d %s: %v\n", episode, e.ID, err)
			failed++
			continue
		}
		segs = skipSegments(segs)
		if len(segs) == 0 {
			fmt.Printf("  E%02d no segments  %s\n", episode, e.Title)
			empty++
			continue
		}

		if err := writeSegmentsCSV(path, segs); err != nil {
			fmt.Fprintf(os.Stderr, "  E%02d writing %s: %v\n", episode, path, err)
			failed++
			continue
		}
		fmt.Printf("  E%02d %d segment(s)  %s\n", episode, len(segs), e.Title)
		written++
	}

	fmt.Printf("Done: %d written, %d without segments, %d already present, %d failed\n",
		written, empty, skipped, failed)
	if failed > 0 {
		return fmt.Errorf("%d video(s) failed", failed)
	}
	return nil
}

// listPlaylist returns the videos in a playlist in playlist order.
func listPlaylist(url string) ([]playlistEntry, string, error) {
	if _, err := exec.LookPath("yt-dlp"); err != nil {
		return nil, "", fmt.Errorf("yt-dlp not found on PATH")
	}
	out, err := exec.Command("yt-dlp", "--flat-playlist", "-J", url).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return nil, "", fmt.Errorf("yt-dlp: %s", ee.Stderr)
		}
		return nil, "", fmt.Errorf("yt-dlp: %w", err)
	}

	var pl struct {
		Title   string          `json:"title"`
		Entries []playlistEntry `json:"entries"`
	}
	if err := json.Unmarshal(out, &pl); err != nil {
		return nil, "", fmt.Errorf("parsing yt-dlp output: %w", err)
	}
	return pl.Entries, pl.Title, nil
}

// skipSegments keeps only ranges meant to be cut, dropping highlight points,
// full-video labels and chapter markers, and sorts them by start time.
func skipSegments(segs []sponsorblock.Segment) []sponsorblock.Segment {
	var out []sponsorblock.Segment
	for _, s := range segs {
		if (s.ActionType == "skip" || s.ActionType == "mute") && s.End > s.Start {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

func writeSegmentsCSV(path string, segs []sponsorblock.Segment) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	for _, s := range segs {
		w.Write([]string{
			strconv.FormatFloat(s.Start, 'f', 3, 64),
			strconv.FormatFloat(s.End, 'f', 3, 64),
			s.Category,
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
