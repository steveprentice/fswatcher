package render

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/alecthomas/chroma/v2/quick"
	"golang.org/x/term"

	"fswatcher/internal/model"
)

const (
	ansiReset   = "\033[0m"
	ansiBold    = "\033[1m"
	ansiFaint   = "\033[2m"
	ansiGray    = "\033[38;5;245m"
	ansiBlue    = "\033[38;5;75m"
	ansiGreen   = "\033[38;5;82m"
	ansiRed     = "\033[38;5;203m"
	ansiYellow  = "\033[38;5;220m"
	ansiMagenta = "\033[38;5;213m"
	ansiCyan    = "\033[38;5;87m"
)

type PrettyRenderer struct {
	out    io.Writer
	color  bool
	syntax bool
}

func NewPrettyRenderer(out io.Writer, syntax bool) *PrettyRenderer {
	return &PrettyRenderer{
		out:    out,
		color:  supportsColor(out),
		syntax: syntax,
	}
}

func (r *PrettyRenderer) Render(event model.Event) {
	ts := event.Timestamp.Format("15:04:05.000")
	line := fmt.Sprintf("%s %s %s", r.paint(ansiGray, ts), r.eventLabel(event.Event), r.paint(ansiBlue, event.Path))

	meta := make([]string, 0, 4)
	if event.GitStatus != "" {
		meta = append(meta, event.GitStatus)
	}
	if event.IsDir {
		meta = append(meta, "dir")
	}
	if event.Mode == model.ModeRaw && event.Op != "" {
		meta = append(meta, "op="+event.Op)
	}
	if event.Error != "" {
		meta = append(meta, "error="+event.Error)
	}
	if len(meta) > 0 {
		line += " " + r.paint(ansiFaint, "["+strings.Join(meta, ", ")+"]")
	}

	fmt.Fprintln(r.out, line)

	if event.Diff != nil {
		r.renderDiff(event.Diff)
	}
}

func (r *PrettyRenderer) renderDiff(diff *model.DiffResult) {
	switch diff.Kind {
	case model.DiffKindSkipped:
		msg := "diff skipped"
		if diff.SkippedReason != "" {
			msg += ": " + diff.SkippedReason
		}
		r.printIndented(r.paint(ansiYellow, msg))
		return
	case model.DiffKindFullFile:
		header := r.paint(ansiMagenta, "full file view")
		if diff.Language != "" {
			header += r.paint(ansiFaint, " ["+diff.Language+"]")
		}
		r.printIndented(header)

		if r.syntax {
			highlighted, err := r.highlight(diff.Text, diff.Language)
			if err == nil {
				r.printIndented(highlighted)
			} else {
				r.printIndented(diff.Text)
			}
		} else {
			r.printIndented(diff.Text)
		}
	default:
		r.printIndented(r.colorizeDiff(diff.Text))
	}

	if diff.Truncated {
		r.printIndented(r.paint(ansiYellow, "... output truncated by --max-diff-bytes"))
	}
}

func (r *PrettyRenderer) highlight(text, language string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", nil
	}
	if language == "" {
		language = "plaintext"
	}

	var b strings.Builder
	err := quick.Highlight(&b, text, language, "terminal16m", "monokai")
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}

func (r *PrettyRenderer) colorizeDiff(text string) string {
	if !r.color {
		return text
	}

	lines := strings.Split(text, "\n")
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "@@"):
			lines[i] = r.paint(ansiCyan, line)
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			lines[i] = r.paint(ansiGreen, line)
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			lines[i] = r.paint(ansiRed, line)
		case strings.HasPrefix(line, "diff "), strings.HasPrefix(line, "index "), strings.HasPrefix(line, "---"), strings.HasPrefix(line, "+++"):
			lines[i] = r.paint(ansiYellow, line)
		}
	}
	return strings.Join(lines, "\n")
}

func (r *PrettyRenderer) printIndented(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		fmt.Fprintln(r.out, "  "+line)
	}
}

func (r *PrettyRenderer) paint(style, text string) string {
	if !r.color || text == "" {
		return text
	}
	return style + text + ansiReset
}

func (r *PrettyRenderer) eventLabel(event string) string {
	style := ansiBold
	switch event {
	case model.EventCreate:
		style += ansiGreen
	case model.EventWrite:
		style += ansiCyan
	case model.EventRemove:
		style += ansiRed
	case model.EventRename:
		style += ansiMagenta
	case model.EventChmod:
		style += ansiYellow
	case model.EventRead:
		style += ansiBlue
	case model.EventError:
		style += ansiRed
	default:
		style += ansiGray
	}
	return r.paint(style, event)
}

func supportsColor(out io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}

	file, ok := out.(*os.File)
	if !ok {
		return false
	}

	return term.IsTerminal(int(file.Fd()))
}
