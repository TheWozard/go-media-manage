package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type MediaType string

const (
	TypeTV    MediaType = "tv"
	TypeMovie MediaType = "movie"
	TypeAuto  MediaType = "auto"
)

// MediaFile represents a single discovered media file.
type MediaFile struct {
	Path    string
	Dir     string
	Base    string // filename without extension
	Ext     string
	Type    MediaType
	Title   string
	Year    int
	Season  int
	Episode int
}

var VideoExts = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true,
	".mov": true, ".wmv": true, ".m4v": true,
	".ts": true, ".m2ts": true,
}

// TV patterns: matches S01E02, 1x02, s01e02, etc.
var tvPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)[._\s-]s(\d{1,2})e(\d{1,3})`),
	regexp.MustCompile(`(?i)[._\s-](\d{1,2})x(\d{2,3})`),
	regexp.MustCompile(`(?i)[._\s-](\d{1,2})x(\d{2,3})[._\s-]`),
}

// Movie year pattern
var yearPattern = regexp.MustCompile(`\((\d{4})\)|[._\s](\d{4})[._\s]`)

// seasonDirPattern matches directory names like "Season 1", "Season 01", "S01", "s2".
var seasonDirPattern = regexp.MustCompile(`(?i)^s(?:eason\s*)?(\d{1,2})$`)

// bareEpPattern matches filenames that start with an episode number followed by a
// dash or space separator, e.g. "01 - Title" or "01-Title".
var bareEpPattern = regexp.MustCompile(`^(\d{1,3})[\s-]`)

// ParseBareEpisode returns the leading episode number from a base filename (no
// extension) such as "01 - Title" or "042-Title". It also handles a filename
// that is entirely numeric (e.g. "42"). Returns 0 if no episode number is found.
func ParseBareEpisode(base string) int {
	if n, err := strconv.Atoi(base); err == nil {
		return n
	}
	m := bareEpPattern.FindStringSubmatch(base)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// ParseSeasonDir returns the season number and whether the directory name matches
// a season pattern (e.g. "Season 0", "Season 1", "S01", "Specials"). Returns
// (0, false) for names that are not recognised as a season directory.
func ParseSeasonDir(dir string) (int, bool) {
	name := strings.TrimSpace(filepath.Base(dir))
	if strings.EqualFold(name, "Specials") {
		return 0, true
	}
	m := seasonDirPattern.FindStringSubmatch(name)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	return n, true
}

// cleanTitle converts file path separators and dots/underscores to spaces, strips junk.
func cleanTitle(raw string) string {
	// Remove everything from the season/episode marker onward
	for _, re := range tvPatterns {
		if loc := re.FindStringIndex(strings.ToLower(raw)); loc != nil {
			raw = raw[:loc[0]]
		}
	}
	// Remove year patterns
	if loc := yearPattern.FindStringIndex(raw); loc != nil {
		raw = raw[:loc[0]]
	}
	// Replace dots, underscores, hyphens with spaces
	r := strings.NewReplacer(".", " ", "_", " ", "-", " ")
	raw = r.Replace(raw)
	// Collapse multiple spaces
	raw = strings.Join(strings.Fields(raw), " ")
	return strings.TrimSpace(raw)
}

// parseYear returns the year found in a file or directory name, or 0 if none.
func parseYear(name string) int {
	m := yearPattern.FindStringSubmatch(name)
	if m == nil {
		return 0
	}
	for _, g := range m[1:] {
		if g != "" {
			n, _ := strconv.Atoi(g)
			return n
		}
	}
	return 0
}

func ParseFile(path string, hint MediaType) (*MediaFile, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if !VideoExts[ext] {
		return nil, fmt.Errorf("not a video file")
	}

	base := filepath.Base(path)
	baseNoExt := strings.TrimSuffix(base, filepath.Ext(base))

	mf := &MediaFile{
		Path: path,
		Dir:  filepath.Dir(path),
		Base: baseNoExt,
		Ext:  ext,
	}

	// Try TV patterns first (unless told it's a movie)
	if hint != TypeMovie {
		for _, re := range tvPatterns {
			m := re.FindStringSubmatch(baseNoExt)
			if m != nil {
				s, _ := strconv.Atoi(m[1])
				e, _ := strconv.Atoi(m[2])
				mf.Type = TypeTV
				mf.Season = s
				mf.Episode = e
				mf.Title = cleanTitle(baseNoExt)
				return mf, nil
			}
		}

		// Fall back: bare numeric filename (e.g. "1.mkv") inside a "Season N" directory
		if ep, err := strconv.Atoi(baseNoExt); err == nil {
			if s, ok := ParseSeasonDir(filepath.Dir(path)); ok {
				mf.Type = TypeTV
				mf.Season = s
				mf.Episode = ep
				mf.Title = cleanTitle(filepath.Base(filepath.Dir(filepath.Dir(path))))
				return mf, nil
			}
		}

		// Fall back: "NN - Title" or "NN-Title" inside a "Season N" directory
		if m := bareEpPattern.FindStringSubmatch(baseNoExt); m != nil {
			if s, ok := ParseSeasonDir(filepath.Dir(path)); ok {
				ep, _ := strconv.Atoi(m[1])
				mf.Type = TypeTV
				mf.Season = s
				mf.Episode = ep
				mf.Title = cleanTitle(filepath.Base(filepath.Dir(filepath.Dir(path))))
				return mf, nil
			}
		}
	}

	// Fall back to movie — use folder name for title/year (more reliable than filename)
	mf.Type = TypeMovie
	folderName := filepath.Base(filepath.Dir(path))
	mf.Year = parseYear(folderName)
	mf.Title = cleanTitle(folderName)
	return mf, nil
}

// ScanResult holds everything found under a directory.
type ScanResult struct {
	RootDir   string
	MediaType MediaType
	Title     string // inferred show/movie title
	Year      int
	Files     []*MediaFile
}

// Scan walks dir and returns grouped results. A directory without video files is
// not an error: the title and year come from the directory name, and MediaType is
// the hint (so it stays TypeAuto when there is nothing to detect the type from).
func Scan(dir string, hint MediaType) (*ScanResult, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("accessing directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}

	result := &ScanResult{RootDir: dir}
	var files []*MediaFile

	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries
		}
		if d.IsDir() {
			return nil
		}
		mf, err := ParseFile(path, hint)
		if err != nil {
			return nil // not a video file, skip
		}
		files = append(files, mf)
		return nil
	})
	if err != nil {
		return nil, err
	}

	if len(files) == 0 {
		name := filepath.Base(dir)
		result.MediaType = hint
		result.Title = cleanTitle(name)
		if hint != TypeTV {
			result.Year = parseYear(name)
		}
		return result, nil
	}

	result.Files = files

	// Determine overall type: if any file parsed as TV, treat as TV
	tvCount, movieCount := 0, 0
	for _, f := range files {
		if f.Type == TypeTV {
			tvCount++
		} else {
			movieCount++
		}
	}

	if hint == TypeTV || (hint == TypeAuto && tvCount > movieCount) {
		result.MediaType = TypeTV
		// Title comes from the root directory name (most reliable for TV)
		result.Title = cleanTitle(filepath.Base(dir))
	} else {
		result.MediaType = TypeMovie
		result.Title = files[0].Title
		result.Year = files[0].Year
	}

	return result, nil
}
