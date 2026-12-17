package git

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"tether/internal/sessions"
)

type numstat struct {
	added   int
	removed int
	binary  bool
}

func parseStatus(raw []byte) (RepoStatus, bool) {
	status := RepoStatus{Files: []FileStatus{}}
	records := bytes.Split(raw, []byte{0})
	var oid string
	var detached, unborn bool

	for i := 0; i < len(records); i++ {
		rec := string(records[i])
		if rec == "" {
			continue
		}
		switch {
		case strings.HasPrefix(rec, "# branch.oid "):
			oid = strings.TrimPrefix(rec, "# branch.oid ")
			if oid == "(initial)" {
				unborn = true
			}
		case strings.HasPrefix(rec, "# branch.head "):
			head := strings.TrimPrefix(rec, "# branch.head ")
			if head == "(detached)" {
				detached = true
			} else {
				status.Branch = head
			}
		case strings.HasPrefix(rec, "# branch.ab "):
			ab := strings.TrimPrefix(rec, "# branch.ab ")
			fields := strings.Fields(ab)
			if len(fields) >= 2 {
				status.Ahead, _ = strconv.Atoi(strings.TrimPrefix(fields[0], "+"))
				status.Behind, _ = strconv.Atoi(strings.TrimPrefix(fields[1], "-"))
			}
		case strings.HasPrefix(rec, "1 "):
			parts := strings.SplitN(rec, " ", 9)
			if len(parts) == 9 && len(parts[1]) == 2 {
				xy := parts[1]
				status.Files = append(status.Files, FileStatus{
					Path:     parts[8],
					Status:   mapXY(xy),
					Staged:   xy[0] != '.',
					Unstaged: xy[1] != '.',
				})
			}
		case strings.HasPrefix(rec, "2 "):
			parts := strings.SplitN(rec, " ", 10)
			var oldPath string
			if i+1 < len(records) {
				i++
				oldPath = string(records[i])
			}
			if len(parts) == 10 && len(parts[1]) == 2 {
				xy := parts[1]
				status.Files = append(status.Files, FileStatus{
					Path:     parts[9],
					OldPath:  oldPath,
					Status:   mapXY(xy),
					Staged:   xy[0] != '.',
					Unstaged: xy[1] != '.',
				})
			}
		case strings.HasPrefix(rec, "u "):
			parts := strings.SplitN(rec, " ", 11)
			if len(parts) == 11 && len(parts[1]) == 2 {
				xy := parts[1]
				status.Files = append(status.Files, FileStatus{
					Path:     parts[10],
					Status:   "conflicted",
					Staged:   xy[0] != '.',
					Unstaged: xy[1] != '.',
				})
			}
		case strings.HasPrefix(rec, "? "):
			status.Files = append(status.Files, FileStatus{
				Path:     rec[2:],
				Status:   "untracked",
				Unstaged: true,
			})
		}
	}

	if detached && status.Branch == "" {
		if len(oid) >= 7 {
			status.Branch = "HEAD (" + oid[:7] + ")"
		} else {
			status.Branch = "HEAD (detached)"
		}
	}
	return status, unborn
}

func mapXY(xy string) string {
	x, y := xy[0], xy[1]
	switch {
	case x == 'R' || y == 'R':
		return "renamed"
	case x == 'C' || y == 'C':
		return "copied"
	case x == 'A':
		return "added"
	case x == 'D' || y == 'D':
		return "deleted"
	default:
		return "modified"
	}
}

func parseNumstat(raw []byte) map[string]numstat {
	result := map[string]numstat{}
	records := bytes.Split(raw, []byte{0})
	for i := 0; i < len(records); i++ {
		rec := string(records[i])
		if rec == "" {
			continue
		}
		parts := strings.SplitN(rec, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		var stat numstat
		if parts[0] == "-" && parts[1] == "-" {
			stat.binary = true
		} else {
			stat.added, _ = strconv.Atoi(parts[0])
			stat.removed, _ = strconv.Atoi(parts[1])
		}
		path := parts[2]
		if path == "" && i+2 < len(records) {
			// With -z, renames emit an empty path field followed by oldPath and newPath NUL records.
			i += 2
			path = string(records[i])
		}
		if path != "" {
			result[path] = stat
		}
	}
	return result
}

func parseUnifiedDiff(raw []byte) []sessions.Hunk {
	var hunks []sessions.Hunk
	var current *sessions.Hunk

	for _, line := range splitLines(string(raw)) {
		if strings.HasPrefix(line, "@@ ") {
			hunk, ok := parseHunkHeader(line)
			if ok {
				if current != nil {
					hunks = append(hunks, *current)
				}
				current = &hunk
			}
			continue
		}
		if current == nil {
			continue
		}
		if strings.HasPrefix(line, "diff --git ") {
			hunks = append(hunks, *current)
			current = nil
			continue
		}
		if len(line) == 0 {
			continue
		}
		switch line[0] {
		case ' ', '+', '-':
			current.Lines = append(current.Lines, line)
		case '\\':
			// Skip "\ No newline at end of file" so it isn't rendered as a context line.
		}
	}
	if current != nil {
		hunks = append(hunks, *current)
	}
	return hunks
}

func parseHunkHeader(line string) (sessions.Hunk, bool) {
	rest, ok := strings.CutPrefix(line, "@@ ")
	if !ok {
		return sessions.Hunk{}, false
	}
	end := strings.Index(rest, " @@")
	if end < 0 {
		return sessions.Hunk{}, false
	}
	ranges := strings.Fields(rest[:end])
	if len(ranges) < 2 {
		return sessions.Hunk{}, false
	}
	oldStart, oldLines, ok1 := parseRange(ranges[0], '-')
	newStart, newLines, ok2 := parseRange(ranges[1], '+')
	if !ok1 || !ok2 {
		return sessions.Hunk{}, false
	}
	return sessions.Hunk{
		OldStart: oldStart,
		OldLines: oldLines,
		NewStart: newStart,
		NewLines: newLines,
		Lines:    []string{},
	}, true
}

func parseRange(token string, prefix byte) (int, int, bool) {
	if len(token) == 0 || token[0] != prefix {
		return 0, 0, false
	}
	body := token[1:]
	if startStr, countStr, hasComma := strings.Cut(body, ","); hasComma {
		start, err1 := strconv.Atoi(startStr)
		count, err2 := strconv.Atoi(countStr)
		return start, count, err1 == nil && err2 == nil
	}
	start, err := strconv.Atoi(body)
	return start, 1, err == nil
}

func countUntrackedLines(folder, relPath string) (int, bool) {
	fullPath := filepath.Join(folder, filepath.FromSlash(relPath))
	info, err := os.Lstat(fullPath)
	if err != nil || !info.Mode().IsRegular() {
		return 0, false
	}
	if info.Size() > maxDiffBytes {
		return 0, false
	}
	file, err := os.Open(fullPath)
	if err != nil {
		return 0, false
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxDiffBytes+1))
	if err != nil || len(data) > maxDiffBytes {
		return 0, false
	}
	if isBinaryData(data) {
		return 0, true
	}
	if len(data) == 0 {
		return 0, false
	}
	return len(splitLines(string(data))), false
}

func isBinaryData(data []byte) bool {
	if len(data) > binaryProbe {
		data = data[:binaryProbe]
	}
	return bytes.IndexByte(data, 0) >= 0
}

func isBinaryDiffOutput(raw []byte) bool {
	return bytes.Contains(raw, []byte("\nBinary files ")) ||
		bytes.HasPrefix(raw, []byte("Binary files ")) ||
		bytes.Contains(raw, []byte("\nGIT binary patch\n"))
}

func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func formatSize(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(size)/(1<<10))
	default:
		return fmt.Sprintf("%d B", size)
	}
}
