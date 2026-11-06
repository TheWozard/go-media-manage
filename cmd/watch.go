package cmd

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"go-media-manage/internal/encode"
)

var (
	flagWatchDir            string
	flagWatchOutputDir      string
	flagWatchPreset         string
	flagWatchQuality        int
	flagWatchDeleteOriginal bool
	flagWatchCheckInterval  time.Duration
)

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Watch a folder for MKV rips and encode them with HandBrake",
	Long: `Polls a watch folder (and one level of subfolders) for MKV files, such as
MakeMKV rips, and encodes each one with the HandBrake flatpak. The
subfolder structure is kept in the output directory.

Files modified in the last minute are skipped until they finish writing.
After a successful encode the original is moved to
~/Videos/.completed-originals, or deleted with --delete-original. Sleep is
blocked with systemd-inhibit while an encode is running.`,
	Args: cobra.NoArgs,
	RunE: runWatch,
}

func init() {
	home, _ := os.UserHomeDir()
	watchCmd.Flags().StringVar(&flagWatchDir, "watch-dir", filepath.Join(home, "Videos", "mkv-input"), "Source directory to watch")
	watchCmd.Flags().StringVar(&flagWatchOutputDir, "output-dir", filepath.Join(home, "Videos", "encoded"), "Output directory for encoded files")
	watchCmd.Flags().StringVar(&flagWatchPreset, "preset", "H.264 MKV 1080p30", "HandBrake preset")
	watchCmd.Flags().IntVar(&flagWatchQuality, "quality", 22, "CRF quality 0-51, lower is better")
	watchCmd.Flags().BoolVar(&flagWatchDeleteOriginal, "delete-original", false, "Delete original files after encoding")
	watchCmd.Flags().DurationVar(&flagWatchCheckInterval, "check-interval", 30*time.Second, "Time between directory checks")
	rootCmd.AddCommand(watchCmd)
}

func runWatch(cmd *cobra.Command, args []string) error {
	if err := encode.CheckDependencies(); err != nil {
		return err
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	w, err := encode.New(encode.Options{
		WatchDir:       flagWatchDir,
		OutputDir:      flagWatchOutputDir,
		CompletedDir:   filepath.Join(home, "Videos", ".completed-originals"),
		LogDir:         filepath.Join(home, ".local", "share", "mkv-watcher", "logs"),
		Preset:         flagWatchPreset,
		Quality:        flagWatchQuality,
		Audio:          "1,2",
		Subtitles:      "scan,1,2",
		Format:         "av_mkv",
		CheckInterval:  flagWatchCheckInterval,
		MinFileAge:     time.Minute,
		DeleteOriginal: flagWatchDeleteOriginal,
	})
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return w.Run(ctx)
}
