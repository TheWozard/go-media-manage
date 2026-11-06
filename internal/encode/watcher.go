// Package encode watches a folder for MKV rips and re-encodes them with HandBrake.
package encode

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const handbrakeApp = "fr.handbrake.ghb"

type Options struct {
	WatchDir       string
	OutputDir      string
	CompletedDir   string
	LogDir         string
	Preset         string
	Quality        int
	Audio          string
	Subtitles      string
	Format         string // av_mkv or av_mp4
	CheckInterval  time.Duration
	MinFileAge     time.Duration
	DeleteOriginal bool
}

type Watcher struct {
	opts Options
	log  *log.Logger
}

// New creates the working directories and opens the watcher log.
func New(opts Options) (*Watcher, error) {
	for _, d := range []string{opts.WatchDir, opts.OutputDir, opts.CompletedDir, opts.LogDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			return nil, fmt.Errorf("creating %s: %w", d, err)
		}
	}
	f, err := os.OpenFile(filepath.Join(opts.LogDir, "watcher.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("opening watcher log: %w", err)
	}
	return &Watcher{
		opts: opts,
		log:  log.New(io.MultiWriter(os.Stdout, f), "", log.LstdFlags),
	}, nil
}

// CheckDependencies verifies HandBrake is installed as a flatpak.
func CheckDependencies() error {
	out, err := exec.Command("flatpak", "list").Output()
	if err != nil {
		return fmt.Errorf("flatpak not available: %w", err)
	}
	if !bytes.Contains(out, []byte(handbrakeApp)) {
		return fmt.Errorf("HandBrake not found — install: flatpak install flathub %s", handbrakeApp)
	}
	return nil
}

// Run polls the watch directory until ctx is cancelled.
func (w *Watcher) Run(ctx context.Context) error {
	w.log.Printf("Watching %s → %s", w.opts.WatchDir, w.opts.OutputDir)
	for {
		files, err := w.findFiles()
		if err != nil {
			w.log.Printf("[ERROR] scanning watch dir: %v", err)
		}
		for _, f := range files {
			if ctx.Err() != nil {
				break
			}
			if !w.isStable(f) {
				w.log.Printf("Skipping unstable file: %s", filepath.Base(f))
				continue
			}
			if err := w.encode(f); err != nil {
				w.log.Printf("[ERROR] %v", err)
			}
		}

		select {
		case <-ctx.Done():
			w.log.Printf("Shutting down watcher...")
			return nil
		case <-time.After(w.opts.CheckInterval):
		}
	}
}

// findFiles returns MKV files directly in the watch dir or one subdirectory deep.
func (w *Watcher) findFiles() ([]string, error) {
	var files []string
	for _, pattern := range []string{"*", filepath.Join("*", "*")} {
		matches, err := filepath.Glob(filepath.Join(w.opts.WatchDir, pattern))
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			if strings.EqualFold(filepath.Ext(m), ".mkv") {
				if info, err := os.Stat(m); err == nil && info.Mode().IsRegular() {
					files = append(files, m)
				}
			}
		}
	}
	sort.Strings(files)
	return files, nil
}

// isStable reports whether the file hasn't been modified within MinFileAge,
// i.e. MakeMKV has likely finished writing it.
func (w *Watcher) isStable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && time.Since(info.ModTime()) > w.opts.MinFileAge
}

func (w *Watcher) encode(input string) error {
	base := filepath.Base(input)
	stem := strings.TrimSuffix(base, filepath.Ext(base))

	// Preserve the subdirectory (e.g. a disc folder) under the output dirs.
	rel, err := filepath.Rel(w.opts.WatchDir, filepath.Dir(input))
	if err != nil {
		rel = "."
	}
	outputSubdir := filepath.Join(w.opts.OutputDir, rel)
	completedSubdir := filepath.Join(w.opts.CompletedDir, rel)
	for _, d := range []string{outputSubdir, completedSubdir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			return err
		}
	}

	ext := ".mp4"
	if w.opts.Format == "av_mkv" {
		ext = ".mkv"
	}
	output := filepath.Join(outputSubdir, stem+ext)
	logPath := filepath.Join(w.opts.LogDir, stem+".log")

	// An existing output means a previous encode was interrupted; keep it aside and redo.
	if fileExists(output) {
		backup := filepath.Join(outputSubdir, fmt.Sprintf("%s.old.%d%s", stem, time.Now().Unix(), ext))
		if err := os.Rename(output, backup); err != nil {
			return fmt.Errorf("backing up existing output: %w", err)
		}
		w.log.Printf("[WARN] Output already exists, renamed to %s and re-encoding: %s", filepath.Base(backup), base)
	}

	w.log.Printf("Starting encode: %s (%s)", base, fileSize(input))
	w.log.Printf("  Preset: %s, Quality: CRF %d", w.opts.Preset, w.opts.Quality)

	logFile, err := os.Create(logPath)
	if err != nil {
		return fmt.Errorf("creating encode log: %w", err)
	}
	defer logFile.Close()

	args := []string{
		// Block sleep and idle while encoding so long encodes aren't interrupted.
		"--what=sleep:idle:handle-lid-switch",
		"--who=gmm watch",
		"--why=HandBrake encoding in progress",
		"--mode=block",
		"flatpak", "run", "--command=HandBrakeCLI", handbrakeApp,
		"--input", input,
		"--output", output,
		"--preset", w.opts.Preset,
		"--quality", fmt.Sprint(w.opts.Quality),
		"--audio", w.opts.Audio,
		"--aencoder", "av_aac",
		"--ab", "160",
		"--format", w.opts.Format,
	}
	if w.opts.Subtitles != "" {
		args = append(args, "--subtitle", w.opts.Subtitles, "--subtitle-burned=none")
	}

	progress := &progressWriter{dst: logFile}
	cmd := exec.Command("systemd-inhibit", args...)
	cmd.Stdout = progress
	cmd.Stderr = logFile

	start := time.Now()
	err = cmd.Run()
	fmt.Print("\r\033[K")
	if err != nil {
		return fmt.Errorf("encode failed: %s (see %s): %w", base, logPath, err)
	}

	d := time.Since(start).Round(time.Second)
	w.log.Printf("Encode completed: %s", base)
	w.log.Printf("  Time: %dm %ds", int(d.Minutes()), int(d.Seconds())%60)
	w.log.Printf("  Input:  %s", fileSize(input))
	w.log.Printf("  Output: %s", fileSize(output))

	if w.opts.DeleteOriginal {
		if err := os.Remove(input); err != nil {
			return fmt.Errorf("deleting original: %w", err)
		}
		w.log.Printf("  Deleted original file")
	} else {
		if err := os.Rename(input, filepath.Join(completedSubdir, base)); err != nil {
			return fmt.Errorf("moving original: %w", err)
		}
		w.log.Printf("  Moved original to: %s", completedSubdir)
	}
	return nil
}

// progressPattern matches HandBrakeCLI progress, e.g.
// "Encoding: task 1 of 1, 45.23 % (120.5 fps, avg 118.3 fps, ETA 00h12m03s)".
var progressPattern = regexp.MustCompile(`Encoding: task \d+ of \d+, (\d+\.\d+) %(?:.*?ETA (\d+h\d+m\d+s))?`)

// progressWriter copies HandBrake's stdout to dst and redraws a single
// progress line on the terminal from the \r-separated status updates.
type progressWriter struct {
	dst io.Writer
	buf []byte
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.buf = append(p.buf, b...)
	if i := bytes.LastIndexAny(p.buf, "\r\n"); i >= 0 {
		if m := lastProgress(p.buf[:i]); m != "" {
			fmt.Printf("\r\033[K  %s", m)
		}
		p.buf = p.buf[i+1:]
	}
	return p.dst.Write(b)
}

func lastProgress(b []byte) string {
	all := progressPattern.FindAllSubmatch(b, -1)
	if len(all) == 0 {
		return ""
	}
	m := all[len(all)-1]
	if len(m[2]) > 0 {
		return fmt.Sprintf("Encoding: %s%% ETA %s", m[1], m[2])
	}
	return fmt.Sprintf("Encoding: %s%%", m[1])
}

func fileSize(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return "unknown"
	}
	size := float64(info.Size())
	for _, unit := range []string{"B", "K", "M", "G"} {
		if size < 1024 {
			return fmt.Sprintf("%.1f%s", size, unit)
		}
		size /= 1024
	}
	return fmt.Sprintf("%.1fT", size)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
