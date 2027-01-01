package repl

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// The built-in actions.
const (
	actionRun  = "Run"
	actionCopy = "Copy"
)

/** ActionHandler acts on a piece of text picked from the output. It runs in its
 * own goroutine, like a LineHandler.
 *
 * Parameters:
 *   ctx (context.Context) — done when the command is cancelled
 *   s (*Session) — where the action writes
 *   text (string) — a word or a selection; a selection may hold newlines
 *
 * Returns:
 *   error — printed as "error: ..."
 *
 * Example:
 *   var open repl.ActionHandler = func(ctx context.Context, s *repl.Session, text string) error {
 *       _, err := fmt.Fprintf(s, "opening %s\n", text)
 *       return err
 *   }
 */
type ActionHandler func(ctx context.Context, s *Session, text string) error

/** Action registers a named action on text. "Run" and "Copy" are built in: Run
 * shows the text as if it were typed and sends it to the Line handler, and Copy
 * copies it. Registering either name replaces what it does. The others show on
 * the action bar beside them. Call it before Run.
 *
 * Parameters:
 *   name (string) — what the action is called; an empty name is ignored
 *   h (ActionHandler) — replaces any earlier handler of that name; nil removes
 *     an added action, and gives a built-in one back its own behaviour
 *
 * Example:
 *   r.Action("Open", open)
 */
func (r *Repl) Action(name string, h ActionHandler) {
	if name == "" {
		return
	}
	i := slices.Index(r.added, name)
	builtIn := name == actionRun || name == actionCopy
	if h == nil {
		delete(r.actions, name)
		if i >= 0 {
			r.added = slices.Delete(r.added, i, i+1)
		}
		return
	}
	if r.actions == nil {
		r.actions = map[string]ActionHandler{}
	}
	r.actions[name] = h
	if i < 0 && !builtIn {
		r.added = append(r.added, name)
	}
}

// actionNames lists the actions, the built-in ones first and then the rest in
// the order they were registered.
func (r *Repl) actionNames() []string {
	return append([]string{actionRun, actionCopy}, r.added...)
}

// invoke does the named action on text. All but the built-in Copy are commands,
// so they do nothing while another is running.
func (r *Repl) invoke(name, text string) tea.Cmd {
	if text == "" {
		return nil
	}
	h := r.actions[name]
	switch {
	case h == nil && name == actionCopy:
		return r.copyText(text)
	case r.job != nil:
	case h != nil:
		r.out.deselect()
		r.start(func(ctx context.Context, s *Session) error { return h(ctx, s, text) })
	case name == actionRun:
		r.runLine(text)
	}
	return nil
}

// The brackets and quotes that are trimmed from around a word.
const (
	openers = "([{<\"'`\u201c\u2018"
	closers = ")]}>\"'`\u201d\u2019"
)

// wordIn finds the word at byte offset off of text: what lies between spaces,
// less surrounding brackets and quotes and trailing punctuation. There is none
// at a space, outside the text, or where nothing is left after trimming.
func wordIn(text string, off int) (from, to int, ok bool) {
	if off < 0 || off >= len(text) {
		return 0, 0, false
	}
	if c, _ := utf8.DecodeRuneInString(text[off:]); unicode.IsSpace(c) {
		return 0, 0, false
	}
	from = strings.LastIndexFunc(text[:off], unicode.IsSpace)
	if from < 0 {
		from = 0
	} else {
		_, n := utf8.DecodeRuneInString(text[from:])
		from += n
	}
	to = strings.IndexFunc(text[off:], unicode.IsSpace)
	if to < 0 {
		to = len(text)
	} else {
		to += off
	}
	for from < to {
		word := text[from:to]
		first, n := utf8.DecodeRuneInString(word)
		last, m := utf8.DecodeLastRuneInString(word)
		switch {
		case strings.ContainsRune(".,;:!?", last):
			to -= m
		case strings.ContainsRune(openers, first) && partner(word, first) == len(word):
			// An opener with nothing to close it.
			from += n
		case strings.ContainsRune(openers, first) && partner(word, first) == len(word)-m:
			// A pair around the whole word.
			from, to = from+n, max(from+n, to-m)
		case strings.ContainsRune(closers, last) && unopened(word, last):
			to -= m
		default:
			return from, to, true
		}
	}
	return 0, 0, false
}

// closerOf gives the character that closes opener.
func closerOf(opener rune) rune {
	i := slices.Index([]rune(openers), opener)
	return []rune(closers)[i]
}

// partner is the offset in word of what closes the opener it starts with, or
// the length of word if nothing does.
func partner(word string, opener rune) int {
	closer, depth := closerOf(opener), 0
	for i, c := range word {
		switch {
		case i == 0:
			depth = 1
		case c == closer:
			if depth--; depth == 0 {
				return i
			}
		case c == opener:
			depth++
		}
	}
	return len(word)
}

// unopened reports whether the closer that ends word has nothing opening it.
func unopened(word string, closer rune) bool {
	opener := []rune(openers)[slices.Index([]rune(closers), closer)]
	opens, closes := strings.Count(word, string(opener)), strings.Count(word, string(closer))
	if opener == closer {
		return closes%2 != 0
	}
	return closes > opens
}
