package tdd

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ReadVitestReport reads a recorded Vitest report. (checked)
func ReadVitestReport(report []byte, exitCode int) ([]VitestFile, error) {
	return ReadVitestReportAt(report, exitCode, "/work/")
}

// vitestEscapes finds, in a JSON string, a surrogate pair, an escaped backslash, or else a surrogate alone (6 bytes).
var vitestEscapes = func() *regexp.Regexp {
	b := regexp.QuoteMeta(string(rune(92)))
	return regexp.MustCompile("(?i)" + b + "ud[89ab][0-9a-f]{2}" + b + "ud[c-f][0-9a-f]{2}|" + b + b + "|" + b + "ud[89a-f][0-9a-f]{2}")
}()

// vitestLossy says that a title's JSON string holds a surrogate without its pair, or a byte that is no UTF-8: the
// decoder reads each as U+FFFD, so two titles would read as one.
type vitestLossy bool

func (l *vitestLossy) UnmarshalJSON(raw []byte) error {
	*l = vitestLossy(!utf8.Valid(raw) || slices.ContainsFunc(vitestEscapes.FindAll(raw, -1), func(m []byte) bool { return len(m) == 6 }))
	return nil
}

// vitestLossyFiles says, for each file of the report, whether one of its titles is lossy.
func vitestLossyFiles(report []byte) ([]bool, error) {
	var titles struct {
		TestResults []struct {
			AssertionResults []struct {
				AncestorTitles []vitestLossy
				Title          vitestLossy
			}
		}
	}
	err := json.Unmarshal(report, &titles)
	out := make([]bool, len(titles.TestResults))
	for i, file := range titles.TestResults {
		for _, a := range file.AssertionResults {
			out[i] = out[i] || bool(a.Title) || slices.Contains(a.AncestorTitles, true)
		}
	}
	return out, err
}

// ReadVitestReportAt reads a recorded Vitest report whose file paths lie under root, an absolute directory ending in
// "/": /work/ for Angular, the copy directory /tmp/uw-src/ for React (M0 React of 2026-12-06). A file path outside
// root is an error.
func ReadVitestReportAt(report []byte, exitCode int, root string) ([]VitestFile, error) {
	if !strings.HasPrefix(root, "/") || !strings.HasSuffix(root, "/") || path.Clean(root)+"/" != root {
		return nil, fmt.Errorf("invalid Vitest report root %q", root)
	}
	var result struct {
		TestResults []struct {
			Name             string `json:"name"`
			Message          string `json:"message"`
			Status           string `json:"status"`
			AssertionResults []struct {
				AncestorTitles  []string `json:"ancestorTitles"`
				Title           string   `json:"title"`
				Status          string   `json:"status"`
				FailureMessages []string `json:"failureMessages"`
			} `json:"assertionResults"`
		} `json:"testResults"`
	}
	if err := json.Unmarshal(report, &result); err != nil {
		return nil, err
	}
	ansi := regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
	files := make([]VitestFile, 0, len(result.TestResults))
	lossy, err := vitestLossyFiles(report)
	if err != nil {
		return nil, err
	}
	hasFailure := false
	for i, entry := range result.TestResults {
		if !strings.HasPrefix(entry.Name, root) || !strings.HasPrefix(path.Clean(entry.Name), root) || strings.IndexFunc(entry.Name, unicode.IsSpace) >= 0 {
			return nil, fmt.Errorf("invalid Vitest file path %q", entry.Name)
		}
		file := VitestFile{
			Path:  strings.TrimPrefix(entry.Name, root),
			Error: ansi.ReplaceAllString(entry.Message, ""),
		}
		hasFailedCase := false
		for _, assertion := range entry.AssertionResults {
			c := VitestCase{
				Titles: append(append([]string(nil), assertion.AncestorTitles...), assertion.Title),
				Status: assertion.Status,
			}
			if c.Status == "todo" {
				c.Status = "skipped"
			}
			for _, message := range assertion.FailureMessages {
				c.Failures = append(c.Failures, ansi.ReplaceAllString(message, ""))
			}
			if c.Status == "failed" {
				hasFailure = true
				hasFailedCase = true
			}
			file.Cases = append(file.Cases, c)
		}
		if entry.Status == "failed" && file.Error == "" && !hasFailedCase {
			file.Error = "Vitest file failed without a message or cases"
		}
		if lossy[i] {
			file.Error = "a test title holds a UTF-16 surrogate without its pair, or a byte that is no UTF-8: two titles would read as one name"
		}
		if file.Error != "" {
			hasFailure = true
		}
		files = append(files, file)
	}
	if exitCode != 0 && !hasFailure {
		for i := range files {
			files[i].Error = fmt.Sprintf("Vitest exited with code %d without a reported failure", exitCode)
		}
	}
	return files, nil
}
